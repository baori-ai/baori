package controls

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// Path is where the controls API is served: GET reads, POST applies.
const Path = "/api/controls"

// keyError names the sentence of a refusal in a reply.
const keyError = "error"

// keyState names the state in force in a reply.
const keyState = "state"

// recordLimit is how many of the newest records GET gives the operator.
const recordLimit = 50

// bodyLimit bounds a control's body: a reason, a revision and run ids.
const bodyLimit = 64 << 10

// NotOperator is the sentence a caller without operator rights reads.
const NotOperator = "Only the operator may apply, undo, release or cancel a control."

// Caller is who calls the controls API, as the guard verified them, and whether they hold operator rights.
type Caller struct {
	Who      string
	Operator bool
}

type body struct {
	Reason   string   `json:"reason"`
	Revision *int64   `json:"revision"`
	Runs     []string `json:"runs"`
}

// answer is what GET gives: the state in force, the B7 table, and for the operator the newest records.
type answer struct {
	State    store.ControlState    `json:"state"`
	Table    Table                 `json:"table"`
	Records  []store.ControlRecord `json:"records,omitempty"`
	Queued   *int                  `json:"queued,omitempty"`
	HeldRuns []HeldRun             `json:"heldRuns,omitempty"`
	Capacity string                `json:"capacity,omitempty"`
}

// Handler serves the controls API. callerOf names who calls; only the operator applies or reads the records, and
// every refused attempt is recorded.
func (s *Service) Handler(callerOf func(*http.Request) Caller) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		who := callerOf(r)
		if r.Method == http.MethodGet && r.URL.Path == Path {
			s.read(w, who)
			return
		}
		action, known := s.actionOf(r.URL.Path)
		if r.Method != http.MethodPost || !known {
			reply(w, http.StatusNotFound, map[string]string{keyError: "no such control"})
			return
		}
		s.apply(w, r, who, action)
	})
}

// CrossSite is who a record names for a control posted from another site, which the guard refused before it knew the
// caller.
const CrossSite = "a request from another site"

// RefuseCrossSite records a control the cross-origin protection refused, so the attempt is in the record of controls.
// A request that is not a known control records nothing.
func (s *Service) RefuseCrossSite(r *http.Request, why string) {
	action, known := s.actionOf(r.URL.Path)
	if r.Method != http.MethodPost || !known {
		return
	}
	_ = s.Refuse(Request{Action: action, Who: CrossSite, Revision: -1}, why)
}

// actionOf gives the action a path names: one of the six controls and undos under Path, or release or cancel under
// Path/held. Any other path names none.
func (s *Service) actionOf(path string) (string, bool) {
	rest, under := strings.CutPrefix(path, Path+"/")
	if !under {
		return "", false
	}
	if action, held := strings.CutPrefix(rest, "held/"); held {
		return action, action == store.ControlRelease || action == store.ControlCancel
	}
	return rest, s.known(rest)
}

func (s *Service) known(action string) bool {
	for _, row := range s.table.Rows {
		if action == row.Action || action == row.Undo {
			return true
		}
	}
	return false
}

func (s *Service) read(w http.ResponseWriter, who Caller) {
	held, err := s.State()
	if err != nil {
		reply(w, http.StatusServiceUnavailable, map[string]string{keyError: err.Error()})
		return
	}
	found := answer{State: held, Table: s.table}
	if s.capacity != nil && held.Action == store.ControlEmergencyStop {
		_ = s.capacity.Settle()
		found.Capacity = s.capacity.State()
	}
	if !who.Operator {
		found.State = store.ControlState{Action: held.Action, Revision: held.Revision, At: held.At}
		reply(w, http.StatusOK, found)
		return
	}
	found.Records, err = s.store.ControlRecords(recordLimit)
	heldRuns, queued, listed := s.heldRuns()
	found.HeldRuns, found.Queued = heldRuns, &queued
	if err = errors.Join(err, listed); err != nil {
		reply(w, http.StatusServiceUnavailable, map[string]string{keyError: err.Error()})
		return
	}
	reply(w, http.StatusOK, found)
}

func (s *Service) apply(w http.ResponseWriter, r *http.Request, who Caller, action string) {
	var given body
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, bodyLimit))
	if err != nil || (len(data) > 0 && json.Unmarshal(data, &given) != nil) {
		reply(w, http.StatusBadRequest, map[string]string{keyError: "the body is not a JSON control"})
		return
	}
	req := Request{Action: action, Who: who.Who, Reason: given.Reason, Revision: -1, Runs: given.Runs}
	if given.Revision != nil {
		req.Revision = *given.Revision
	}
	if !who.Operator {
		reply(w, http.StatusForbidden, map[string]string{keyError: errors.Join(s.Refuse(req, NotOperator)).Error()})
		return
	}
	held, err := s.Apply(req)
	var refused *RefusedError
	switch {
	case errors.As(err, &refused):
		reply(w, http.StatusConflict, map[string]any{keyError: refused.Sentence, keyState: held})
	case errors.Is(err, ErrUnsettled):
		reply(w, http.StatusOK, map[string]any{keyState: held, "warning": err.Error()})
	case err != nil:
		reply(w, http.StatusServiceUnavailable, map[string]string{keyError: err.Error()})
	default:
		reply(w, http.StatusOK, map[string]any{keyState: held})
	}
}

func reply(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
