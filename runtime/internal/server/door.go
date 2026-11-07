package server

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/events"
)

// bearerOf reads the key from the Authorization header, the only place a key is taken from.
func bearerOf(r *http.Request) string {
	value, found := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !found {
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
	return s.startPaired(startSpec{runRequest: req, entry: route.Kind + " " + route.Address, actor: actor})
}
