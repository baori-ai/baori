package server

import (
	"encoding/json"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// startSpec is a request with what the guard alone decides: the way in and the actor.
type startSpec struct {
	runRequest
	entry string
	actor events.Actor
}

type runRequest struct {
	Agent    string `json:"agent"`
	Input    any    `json:"input"`
	ThreadID string `json:"threadId"`
}

func (s *Server) startRun(w http.ResponseWriter, r *http.Request) {
	var req runRequest
	if !decodeBody(w, r, &req) {
		return
	}
	runID, started := s.startByKey(w, r, req)
	if !started {
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{runIDKey: runID})
}

func (s *Server) readRun(w http.ResponseWriter, r *http.Request) {
	if !s.guardRead(w, r, r.PathValue("id")) {
		return
	}
	run, steps, err := s.options.Store.LoadRun(r.PathValue("id"))
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	stream, err := s.options.Store.Events(run.ID, 0)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Run   store.Run          `json:"run"`
		Steps []store.StepResult `json:"steps"`
		Plan  json.RawMessage    `json:"plan,omitempty"`
		Cost  store.RunCost      `json:"cost"`
		Evals []map[string]any   `json:"evals"`
	}{run, steps, run.Plan, store.Summarise(run, stream).Cost, evalsOf(stream)})
}

// evalsOf lists the eval.scored values of a run, in the order they were scored.
func evalsOf(stream []events.Event) []map[string]any {
	evals := []map[string]any{}
	for _, event := range stream {
		if event.Type == events.TypeCustom && event.Name == events.NameEvalScored {
			evals = append(evals, event.Value)
		}
	}
	return evals
}
