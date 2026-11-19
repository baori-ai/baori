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
	"github.com/baori-ai/baori/runtime/internal/mcp"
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
	return mcp.Handler(mcp.Backend{List: s.mcpTools, Start: s.mcpStart, Finish: s.mcpFinish}, guardVersion)
}

// mcpFinish answers a started tools/call with the run id, or, when the caller sent Prefer: wait and the run finished
// within the cap, with how it ended and its checked output.
func (s *Server) mcpFinish(r *http.Request, runID string) any {
	if run, waited := s.waitFor(r, runID); waited {
		return entrywait.Answer(run)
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
	runID, err := s.startThrough(route, verdict.Actor, runRequest{Agent: name, Input: input, waiting: s.callerWaits(r)})
	if err != nil {
		s.writeError(w, r, err)
		return "", false
	}
	return runID, true
}
