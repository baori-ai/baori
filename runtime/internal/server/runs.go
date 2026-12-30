package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/waitdue"
	"github.com/baori-ai/baori/runtime/internal/entrywait"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/mcp"
	"github.com/baori-ai/baori/runtime/internal/proxied"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/server/waking"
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
	// deliver is the declared delivery address name the caller picked with Baori-Deliver-To, empty for none.
	deliver string
}

func (s *Server) startRun(w http.ResponseWriter, r *http.Request) {
	var req runRequest
	if !decodeBody(w, r, &req) {
		return
	}
	req.waiting = s.callerWaits(r)
	runID, started := s.startByKey(w, r, req)
	if !started {
		return
	}
	s.answerAccepted(w, r, runID)
}

// answerAccepted answers a started run: with how it ended when the caller asked to wait and it finished within the
// cap, and otherwise 202 with the run id and its follow links, so no caller is left with an empty wait.
func (s *Server) answerAccepted(w http.ResponseWriter, r *http.Request, runID string) {
	if run, waited := s.waitFor(r, runID); waited {
		writeJSON(w, http.StatusOK, entrywait.Answer(run))
		return
	}
	writeJSON(w, http.StatusAccepted, entrywait.Accepted(runID))
}

// MayReadRun says whether the caller of a request may read a run, the check the event stream makes, for the
// references, private channel auth and WebSocket tickets mounted beside it and the MCP task status. A request off
// /api/, as an MCP one, is identified by the door here. An unknown run is refused.
func (s *Server) MayReadRun(r *http.Request, runID string) bool {
	_, readable := s.readable(r, runID)
	return readable
}

func (s *Server) readable(r *http.Request, runID string) (store.Run, bool) {
	run, _, readable := s.readableSteps(r, runID)
	return run, readable
}

// readableSteps is a run the caller may read, with what each of its steps left behind.
func (s *Server) readableSteps(r *http.Request, runID string) (store.Run, []store.StepResult, bool) {
	who, found := r.Context().Value(callerKey{}).(caller)
	if !found {
		who = caller{verdict: s.options.Door.Identify(s.callOf(r))}
	}
	run, steps, err := s.options.Store.LoadRun(runID)
	if err != nil || !who.verdict.Passed() || !s.mayRead(who, run) {
		return store.Run{}, nil, false
	}
	return run, steps, true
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
	return s.waiter.Wait(r.Context(), runID, waking.Left(r.Context(), s.now(), most))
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

func (s *Server) outbox(w http.ResponseWriter, r *http.Request) {
	all, err := s.options.Store.Outbox()
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	messages := slices.DeleteFunc(all, func(m store.Message) bool { return !s.mayRun(callerOf(r), m.RunID) })
	writeJSON(w, http.StatusOK, map[string]any{"messages": messages})
}

type eventRequest struct {
	Name    string `json:"name"`
	Source  string `json:"source"`
	RunID   string `json:"runId"`
	Payload any    `json:"payload"`
}

func (s *Server) deliverEvent(w http.ResponseWriter, r *http.Request) {
	if !fromLoopback(r) {
		writeSentence(w, http.StatusForbidden, "outside events are accepted from this machine only")
		return
	}
	var req eventRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if req.Name == "" {
		writeSentence(w, http.StatusBadRequest, "an event needs a name")
		return
	}
	if req.RunID == "" && !callerOf(r).full() || req.RunID != "" && !s.guardRun(w, r, req.RunID) {
		if req.RunID == "" {
			writeSentence(w, http.StatusForbidden, door.NotForKey)
		}
		return
	}
	delivered, err := s.options.Engine.Deliver(engine.Delivery{
		Event: req.Name, Source: req.Source, RunID: req.RunID, Payload: req.Payload,
	})
	if err != nil {
		s.writeDeliveryError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, delivered)
}

// writeDeliveryError answers a delivery that failed. An event that came after the waitFor step it was for ended is
// refused with the status and a fixed sentence alone, the run id and its data left out: 410 when the step's deadline
// passed, 409 when another event settled it.
func (s *Server) writeDeliveryError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, waitdue.ErrExpired):
		writeSentence(w, http.StatusGone, waitdue.ErrExpired.Error())
	case errors.Is(err, waitdue.ErrSettled):
		writeSentence(w, http.StatusConflict, waitdue.ErrSettled.Error())
	default:
		s.writeError(w, r, err)
	}
}

// fromLoopback judges the connection itself; Host and X-Forwarded-For are for anyone to write. A call a proxy on this
// machine marked as carrying a remote caller is not local, whatever its connection.
func fromLoopback(r *http.Request) bool {
	address, err := netip.ParseAddrPort(r.RemoteAddr)
	return err == nil && address.Addr().Unmap().IsLoopback() && !proxied.Marked(r)
}

// taskStanding answers an MCP task status read: the run as it stands at once, its status read from its card on the
// front desk, with when it was created and last moved on, or no run when the caller may not read it.
func (s *Server) taskStanding(r *http.Request, runID string) map[string]any {
	run, steps, readable := s.readableSteps(r, runID)
	if !readable {
		return map[string]any{}
	}
	created, moved := run.Created, s.lastMoved(run, steps)
	if s.waiter != nil {
		if card, err := s.waiter.Status(runID); err == nil {
			run = card
		}
	}
	answer := entrywait.Answer(run)
	answer[mcp.KeyCreatedAt] = created.UTC().Format(time.RFC3339Nano)
	answer[mcp.KeyLastUpdatedAt] = moved.UTC().Format(time.RFC3339Nano)
	return answer
}

// lastMoved is when a run last moved on: its end, read from its last event, or the latest start of a step or hold.
func (s *Server) lastMoved(run store.Run, steps []store.StepResult) time.Time {
	moved := run.Created
	later := func(at time.Time) {
		if at.After(moved) {
			moved = at
		}
	}
	for _, step := range steps {
		later(step.Started)
	}
	later(run.ParkedAt)
	later(run.HeldAt)
	if entrywait.Finished(run.Status) {
		if stream, err := s.options.Store.Events(run.ID, 0); err == nil && len(stream) > 0 {
			later(stream[len(stream)-1].Timestamp.Time)
		}
	}
	return moved
}
