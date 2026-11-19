package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entrywait"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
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
	// waiting says the caller asked to wait for the run's answer, so its AI steps run live.
	waiting bool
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

// runIDKey names the run id in an answer that starts a run.
const runIDKey = "runId"

// mayRead says whether the caller may read a run's output and status. An operator, the dev key and a mapped person
// read every run; any other caller reads only a run it started itself, of an agent it may run, so a run id alone shows
// nobody another caller's output.
func (s *Server) mayRead(who caller, run store.Run) bool {
	if who.full() || s.mapped(who.verdict.Person) {
		return true
	}
	return s.mayAgent(who, run.Agent) && run.Actor.OrNone() == who.verdict.Actor.OrNone()
}

// guardRead answers 403 and says false when the caller may not read the run. An unknown run passes, so it reads as
// not found.
func (s *Server) guardRead(w http.ResponseWriter, r *http.Request, runID string) bool {
	run, _, err := s.options.Store.LoadRun(runID)
	if err != nil || s.mayRead(callerOf(r), run) {
		return true
	}
	s.refuse(w, r, door.Verdict{Status: http.StatusForbidden, Sentence: door.NotForKey, Key: callerOf(r).verdict.Key})
	return false
}

// waitFor holds a caller of a way in that sent Prefer: wait until its run finishes, within the cap, and gives the
// finished run. A webhook never waits: its vendor wants an answer at once.
func (s *Server) waitFor(r *http.Request, runID string) (store.Run, bool) {
	if !s.callerWaits(r) {
		return store.Run{}, false
	}
	most, _ := s.waiter.Asked(r)
	return s.waiter.Wait(r.Context(), runID, most)
}

// callerWaits says a caller of a way in sent Prefer: wait and will be held for its run; a webhook never is.
func (s *Server) callerWaits(r *http.Request) bool {
	if s.waiter == nil || door.IsWebhookPath(r.URL.Path) {
		return false
	}
	_, asked := s.waiter.Asked(r)
	return asked
}

// waiterOf holds callers that ask to wait for their run, on the hub's signals, reading the run status cards when the
// store keeps them; with no hub nobody waits.
func waiterOf(options Options) *entrywait.Waiter {
	if options.Hub == nil {
		return nil
	}
	var clock entrywait.Clock = scheduler.SystemClock{}
	if options.Clock != nil {
		clock = options.Clock
	}
	load := func(runID string) (store.Run, error) {
		run, _, err := options.Store.LoadRun(runID)
		return run, err
	}
	waiting := entrywait.Options{
		Cap: options.WaitCap, Limit: options.WaitLimit, Clock: clock, Hub: options.Hub, Load: load,
	}
	if cards, ok := options.Store.(interface {
		RunStatus(runID string) (string, bool)
	}); ok {
		waiting.Status = cards.RunStatus
	}
	return entrywait.New(waiting)
}

// readBody reads a body once, refusing it before it is buffered whole when it is over the size cap.
func readBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodySize))
	if err != nil {
		writeSentence(w, http.StatusBadRequest, fmt.Sprintf("the request body is over %d bytes", maxBodySize))
		return nil, false
	}
	return data, true
}

// decodeBody reads a size-limited body strictly and answers 400 itself when it cannot.
func decodeBody(w http.ResponseWriter, r *http.Request, into any) bool {
	data, ok := readBody(w, r)
	return ok && decodeData(w, data, into)
}

// decodeData decodes a body already read, strictly, and answers 400 itself when it cannot.
func decodeData(w http.ResponseWriter, data []byte, into any) bool {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		writeSentence(w, http.StatusBadRequest, "the request body does not match this endpoint: "+err.Error())
		return false
	}
	if dec.More() {
		writeSentence(w, http.StatusBadRequest, "the request body has something after its JSON")
		return false
	}
	return true
}

// keepNotes writes the agent's own NOTES.md, the request's body as it is, in its run's folder (section 7, B20), every
// secret the guard read withheld. A run this key may not reach is refused.
func (s *Server) keepNotes(w http.ResponseWriter, r *http.Request) {
	if s.options.Notes == nil {
		s.noRoute(w, r)
		return
	}
	runID := r.PathValue("id")
	if !s.guardRun(w, r, runID) {
		return
	}
	if _, _, err := s.options.Store.LoadRun(runID); err != nil {
		s.writeError(w, r, err)
		return
	}
	text, err := io.ReadAll(http.MaxBytesReader(w, r.Body, notesCap))
	if err != nil {
		writeSentence(w, http.StatusRequestEntityTooLarge, "the notes are over 1 MiB; keep NOTES.md shorter")
		return
	}
	if err := s.options.Notes.KeepNotes(r.Context(), runID, string(text)); err != nil {
		s.writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// notesCap is the largest NOTES.md the guard keeps.
const notesCap = 1 << 20
