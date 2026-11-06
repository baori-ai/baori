package server

import (
	"encoding/json"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store"
)

type runRequest struct {
	Agent    string `json:"agent"`
	Input    any    `json:"input"`
	ThreadID string `json:"threadId"`
	Entry    string `json:"entry"`
}

func (s *Server) startRun(w http.ResponseWriter, r *http.Request) {
	var req runRequest
	if !decodeBody(w, r, &req) {
		return
	}
	p, err := s.options.Plans.Lookup(req.Agent)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	runID, err := s.options.Engine.Start(engine.StartRequest{
		Plan: p, Input: req.Input, ThreadID: req.ThreadID, Entry: req.Entry,
	})
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"runId": runID})
}

func (s *Server) readRun(w http.ResponseWriter, r *http.Request) {
	run, steps, err := s.options.Store.LoadRun(r.PathValue("id"))
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Run   store.Run          `json:"run"`
		Steps []store.StepResult `json:"steps"`
		Plan  json.RawMessage    `json:"plan,omitempty"`
	}{run, steps, run.Plan})
}
