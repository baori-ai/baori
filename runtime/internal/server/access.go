package server

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/keys"
)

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

func (s *Server) agentOfApproval(id string) (string, error) {
	pending, err := s.options.Store.PendingApprovals()
	if err != nil {
		return "", fmt.Errorf("listing the pending approvals: %w", err)
	}
	for _, approval := range pending {
		if approval.ID == id {
			return approval.RunID, nil
		}
	}
	return "", nil
}
