package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/entrywait"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/mcp"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Reach is one connector tool a live run calls and the hosts its connection reaches, never a key.
type Reach struct {
	Tool  string   `json:"tool"`
	Hosts []string `json:"hosts"`
}

// agentDetail is one agent's line with its samples. The plan is added by hand so its bytes stay those of the file.
type agentDetail struct {
	Agent
	Samples []json.RawMessage `json:"samples"`
}

// agent answers one loaded plan exactly as the guard read it, its refusal when it has one, and its samples.
func (s *Server) agent(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("agent")
	entry, raw, ok := s.options.Plans.Entry(name)
	if !ok {
		s.writeError(w, r, fmt.Errorf("%w: %s", ErrUnknownAgent, name))
		return
	}
	body, err := json.Marshal(agentDetail{Agent: entry, Samples: s.samplesOf(name)})
	if err != nil {
		s.writeError(w, r, fmt.Errorf("encoding the agent %s: %w", name, err))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(withPlan(body, raw))
}

// withPlan splices the file's bytes into the answer, untouched. A file that is not JSON is left out; its refusal says
// why.
func withPlan(body, raw []byte) []byte {
	if !json.Valid(raw) {
		return append(body, '\n')
	}
	trimmed := bytes.TrimSuffix(body, []byte("}"))
	return append(append(append(trimmed, []byte(`,"plan":`)...), raw...), '}', '\n')
}

// samplesOf reads the samples of a loaded agent. Only a name the guard loaded reaches here, and a file that is absent
// or does not hold a list gives none.
func (s *Server) samplesOf(agent string) []json.RawMessage {
	samples := []json.RawMessage{}
	if s.options.Samples == nil {
		return samples
	}
	data, err := fs.ReadFile(s.options.Samples, agent+".json")
	if err != nil || json.Unmarshal(data, &samples) != nil {
		return []json.RawMessage{}
	}
	return samples
}

// guardVersion is what the MCP server says it is.
const guardVersion = "0.1.0"

func (s *Server) mcpHandler() http.HandlerFunc {
	return mcp.Handler(mcp.Backend{
		List: s.mcpTools, Start: s.mcpStart, Finish: s.mcpFinish, Now: s.now,
	}, guardVersion)
}

// answerOf is the answer of a finished run, with the sentence that this is an AI agent on the run that says it.
func answerOf(run store.Run) map[string]any {
	answer := entrywait.Answer(run)
	if run.Disclosure != "" {
		answer["disclosure"] = run.Disclosure
	}
	return answer
}

// mcpFinish answers a started tools/call with the run id, or, when the caller sent Prefer: wait and the run finished
// within the cap, with how it ended and its checked output. A task status read gets the run as it stands.
func (s *Server) mcpFinish(r *http.Request, runID string) any {
	if mcp.Probing(r.Context()) {
		return s.taskStanding(r, runID)
	}
	if run, waited := s.waitFor(r, runID); waited {
		return answerOf(run)
	}
	return map[string]string{runIDKey: runID}
}

// mcpCaller decides who lists or calls: a key that passes, no key from this machine, which sees public routes, or a
// token the door checks per route when the guard trusts issuers. No token is pointed at the resource metadata.
func (s *Server) mcpCaller(w http.ResponseWriter, r *http.Request) (door.Verdict, bool) {
	call := s.callOf(r)
	if call.Bearer == "" && call.Loopback {
		return door.Verdict{}, true
	}
	verdict := s.options.Door.Identify(call)
	if verdict.Passed() || call.Bearer != "" && s.options.Door.Callers != nil {
		return verdict, true
	}
	if s.options.Door.Callers != nil {
		verdict.Challenge = s.options.Door.Callers.Challenge(callers.KindClient)
	}
	s.refuse(w, r, verdict)
	return verdict, false
}

// mcpTools lists exactly the agents routed mcp that the caller may run.
func (s *Server) mcpTools(w http.ResponseWriter, r *http.Request) ([]mcp.Tool, bool) {
	verdict, ok := s.mcpCaller(w, r)
	if !ok {
		return nil, false
	}
	var tools []mcp.Tool
	for _, route := range s.options.Entries.Table().OfKind(entries.KindMCP) {
		p, err := s.options.Plans.Lookup(route.Agent)
		if err != nil || !verdict.MayList(route) && !s.options.Door.Sees(route, s.callOf(r)) {
			continue
		}
		schema := p.Input
		if len(schema) == 0 {
			schema = []byte(`{"type":"object"}`)
		}
		tools = append(tools, mcp.Tool{Name: route.Agent, Description: p.Title, InputSchema: schema})
	}
	return tools, true
}

// unknownTool answers a tool no route names as the door answers a tool the caller may not call, so a call cannot
// learn which tools exist: no key from this machine is 401, a key is 403.
func (s *Server) unknownTool(r *http.Request) door.Verdict {
	if door.Bearer(r.Header.Get("Authorization")) == "" {
		return door.Verdict{Status: http.StatusUnauthorized, Sentence: door.NoKey}
	}
	verdict := s.options.Door.Identify(s.callOf(r))
	return door.Verdict{Status: http.StatusForbidden, Sentence: door.NotForKey, Key: verdict.Key}
}

// mcpStart checks a call against the key's permission on the named agent, never trusting that it was listed.
func (s *Server) mcpStart(w http.ResponseWriter, r *http.Request, name string, input any) (string, bool) {
	if _, ok := s.mcpCaller(w, r); !ok {
		return "", false
	}
	route, routed := s.options.Entries.Table().MCP(name)
	if !routed {
		s.refuse(w, r, s.unknownTool(r))
		return "", false
	}
	verdict := s.options.Door.Admit(route, s.callOf(r))
	if !verdict.Passed() {
		s.refuse(w, r, verdict)
		return "", false
	}
	if !s.awake(w, r) {
		return "", false
	}
	runID, err := s.startThrough(route, verdict.Actor, runRequest{Agent: name, Input: input, waiting: s.callerWaits(r)})
	if err != nil {
		s.writeError(w, r, err)
		return "", false
	}
	return runID, true
}

// startByKey starts an agent through the first of its http or mcp routes that admits the caller's key, delivering
// its outcome to the address Baori-Deliver-To names once the key passes.
func (s *Server) startByKey(w http.ResponseWriter, r *http.Request, req runRequest) (string, bool) {
	if _, err := s.options.Plans.Lookup(req.Agent); err != nil {
		s.writeError(w, r, err)
		return "", false
	}
	routes := s.options.Entries.Table().Callable(req.Agent)
	if len(routes) == 0 {
		writeSentence(w, http.StatusForbidden, NotRouted)
		return "", false
	}
	var first door.Verdict
	for i, route := range routes {
		verdict := s.options.Door.Admit(route, s.callOf(r))
		if verdict.Passed() {
			return s.startAdmitted(w, r, admitted{route: route, actor: verdict.Actor, req: req})
		}
		if i == 0 {
			first = verdict
		}
	}
	s.refuse(w, r, first)
	return "", false
}

// admitted is a start whose key a route admitted: the route, the actor the door gave and the request.
type admitted struct {
	route entries.Route
	actor events.Actor
	req   runRequest
}

// startAdmitted reads Baori-Deliver-To, refusing a bad one before any run is made, and starts the run.
func (s *Server) startAdmitted(w http.ResponseWriter, r *http.Request, start admitted) (string, bool) {
	deliver, picked := s.deliverTo(w, r)
	if !picked {
		return "", false
	}
	req := start.req
	req.deliver = deliver
	runID, err := s.startThrough(start.route, start.actor, req)
	if err != nil {
		s.writeError(w, r, err)
		return "", false
	}
	return runID, true
}

// DeliverToHeader is the request header a caller of an http route or POST /api/runs picks a declared delivery
// address with, by its exact name.
const DeliverToHeader = "Baori-Deliver-To"

// DeliverToRefused is the one sentence of a refused Baori-Deliver-To. It names no declared address and no url.
const DeliverToRefused = "The Baori-Deliver-To header does not name one delivery address declared for this " +
	"project. Send exactly one declared address name, or leave the header out."

// deliverTo gives the address name a caller picked, none without the header, and answers 400 itself for an empty
// value, two values or a name not declared, which is never read as a url.
func (s *Server) deliverTo(w http.ResponseWriter, r *http.Request) (string, bool) {
	values, sent := r.Header[DeliverToHeader]
	if !sent {
		return "", true
	}
	if len(values) == 1 && values[0] != "" {
		if _, declared := s.options.Entries.Table().Delivery(values[0]); declared {
			return values[0], true
		}
	}
	writeSentence(w, http.StatusBadRequest, DeliverToRefused)
	return "", false
}

// startThrough is the one checked start every door uses: the route is the entry, the door's verdict the actor, and a
// picked delivery address goes with the request to the engine, which records it on the run.
func (s *Server) startThrough(route entries.Route, actor events.Actor, req runRequest) (string, error) {
	return s.startPaired(startSpec{runRequest: req, entry: entryOf(route), actor: actor})
}
