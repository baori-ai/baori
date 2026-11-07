package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/mcp"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// bearerOf reads the key from the Authorization header, the only place a key is taken from. The scheme is matched
// without regard to case, as HTTP says.
func bearerOf(r *http.Request) string {
	scheme, value, found := strings.Cut(strings.TrimSpace(r.Header.Get("Authorization")), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(value)
}

func (s *Server) now() time.Time {
	if s.options.Clock != nil {
		return s.options.Clock.Now()
	}
	return time.Now()
}

func (s *Server) callOf(r *http.Request) door.Call {
	return door.Call{Bearer: bearerOf(r), Loopback: fromLoopback(r), Now: s.now()}
}

// refuse answers a door refusal with its status, its sentence and the header that goes with it, and logs it by the
// key's name and the route, never the presented value.
func (s *Server) refuse(w http.ResponseWriter, r *http.Request, verdict door.Verdict) {
	switch verdict.Status {
	case http.StatusUnauthorized:
		w.Header().Set("WWW-Authenticate", "Bearer")
	case http.StatusTooManyRequests:
		w.Header().Set("Retry-After", strconv.Itoa(verdict.RetrySeconds()))
	}
	s.options.Logger.Info("a call was refused at the front door", slog.Int("status", verdict.Status),
		slog.String("route", r.Method+" "+r.URL.Path), slog.String("key", verdict.Key.Name),
		slog.Time("at", s.now()))
	writeSentence(w, verdict.Status, verdict.Sentence)
}

// front serves a routed http address, and answers noRoute for every other path.
func (s *Server) front(w http.ResponseWriter, r *http.Request) {
	route, routed := s.options.Entries.Table().HTTP(r.URL.Path)
	if !routed || r.Method != http.MethodPost {
		s.noRoute(w, r)
		return
	}
	verdict := s.options.Door.Admit(route, s.callOf(r))
	if !verdict.Passed() {
		s.refuse(w, r, verdict)
		return
	}
	var input json.RawMessage
	if !decodeBody(w, r, &input) {
		return
	}
	var value any
	if len(input) > 0 {
		_ = json.Unmarshal(input, &value)
	}
	runID, err := s.startThrough(route, verdict.Actor, runRequest{Agent: route.Agent, Input: value})
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"runId": runID})
}

// startThrough is the one checked start every door uses: the route is the entry, the door's verdict the actor.
func (s *Server) startThrough(route entries.Route, actor events.Actor, req runRequest) (string, error) {
	return s.startPaired(startSpec{runRequest: req, entry: entryOf(route), actor: actor})
}

// NotRouted is the sentence for an agent no route reaches from outside. A caller reads it only past the key check.
const NotRouted = "This agent has no http or mcp route, so it cannot be started from outside. " +
	"Add a route for it in entries/ and build again."

type callerKey struct{}

// caller is who presented a valid key on an /api/ route.
type caller struct {
	verdict door.Verdict
}

// full says the caller passes every /api/ route: the dev key in fakes mode, or a key holding operator.
func (c caller) full() bool {
	return c.verdict.Dev || c.verdict.Key.Holds(keys.Operator)
}

func callerOf(r *http.Request) caller {
	found, _ := r.Context().Value(callerKey{}).(caller)
	return found
}

// operatorOnly says whether a key without operator never passes a route.
func operatorOnly(path string) bool {
	return path == "/api/reload" || path == "/api/workers"
}

// locked puts every /api/ route behind a key: no key or a wrong one is 401 on any guard, and reload and workers need
// the dev key or operator.
func (s *Server) locked(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		verdict := s.options.Door.Identify(s.callOf(r))
		if !verdict.Passed() {
			s.refuse(w, r, verdict)
			return
		}
		who := caller{verdict: verdict}
		if operatorOnly(r.URL.Path) && !who.full() {
			s.refuse(w, r, door.Verdict{Status: http.StatusForbidden, Sentence: door.NotForKey, Key: verdict.Key})
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), callerKey{}, who)))
	})
}

// mayAgent says whether the caller may see and answer the runs of an agent: every one with full rights, otherwise
// those it may start through one of the agent's http or mcp routes.
func (s *Server) mayAgent(who caller, agent string) bool {
	if who.full() {
		return true
	}
	return slices.ContainsFunc(s.options.Entries.Table().Callable(agent), who.verdict.MayRun)
}

// mayRun says whether the caller may see a run, by the run's agent. An unknown run passes, so it reads as not found.
func (s *Server) mayRun(who caller, runID string) bool {
	run, _, err := s.options.Store.LoadRun(runID)
	return err != nil || s.mayAgent(who, run.Agent)
}

// guardRun answers 403 and says false when the caller may not see the run.
func (s *Server) guardRun(w http.ResponseWriter, r *http.Request, runID string) bool {
	if s.mayRun(callerOf(r), runID) {
		return true
	}
	s.refuse(w, r, door.Verdict{Status: http.StatusForbidden, Sentence: door.NotForKey, Key: callerOf(r).verdict.Key})
	return false
}

// startByKey starts an agent through the first of its http or mcp routes that admits the caller's key.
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
			runID, err := s.startThrough(route, verdict.Actor, req)
			if err != nil {
				s.writeError(w, r, err)
				return "", false
			}
			return runID, true
		}
		if i == 0 {
			first = verdict
		}
	}
	s.refuse(w, r, first)
	return "", false
}

func (s *Server) runOfApproval(id string) (string, error) {
	approval, err := s.options.Store.Approval(id)
	if errors.Is(err, store.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("reading the approval: %w", err)
	}
	return approval.RunID, nil
}

// guardVersion is what the MCP server says it is.
const guardVersion = "0.1.0"

func (s *Server) mcpHandler() http.HandlerFunc {
	return mcp.Handler(mcp.Backend{List: s.mcpTools, Start: s.mcpStart}, guardVersion)
}

// mcpCaller decides who lists or calls: a key that passes, or no key from this machine, which sees public routes.
func (s *Server) mcpCaller(w http.ResponseWriter, r *http.Request) (door.Verdict, bool) {
	call := s.callOf(r)
	if call.Bearer == "" && call.Loopback {
		return door.Verdict{}, true
	}
	verdict := s.options.Door.Identify(call)
	if !verdict.Passed() {
		s.refuse(w, r, verdict)
		return verdict, false
	}
	return verdict, true
}

func (s *Server) mayList(verdict door.Verdict, route entries.Route) bool {
	if verdict.Dev || verdict.Key.Name != "" {
		return verdict.MayRun(route)
	}
	return route.Public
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
		if err != nil || !s.mayList(verdict, route) {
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
	if bearerOf(r) == "" {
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
	runID, err := s.startThrough(route, verdict.Actor, runRequest{Agent: name, Input: input})
	if err != nil {
		s.writeError(w, r, err)
		return "", false
	}
	return runID, true
}
