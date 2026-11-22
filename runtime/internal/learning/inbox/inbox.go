// Package inbox is Part 4's proposals inbox, which is the console's one approval inbox. A proposal is a store.Approval
// on Momo's run naming the approve-lessons slot, showing the lesson's proposal card, proposing its text and letting
// the approver change only that text; it is listed by GET /api/approvals and answered through POST
// /api/approvals/{id}, and no proposal table or inbox route stands beside it. Answers wraps the run database so a
// lesson answer is judged by approvers.LessonSlot, counts exactly once whatever repeats or races, writes the approved
// knowledge before it is agreed, so a failed write leaves the entry waiting and the approval open for a retry, and
// closes an expired proposal as not answered. Handler serves the learned list with its versions, undo and switch off,
// both only for a person who confirmed with step-up, the teach action that starts Momo at once, and the counts Egret
// may read, which carry only switches, ids and counts.
package inbox

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/runtenant"
)

// The routes Handler serves, each mounted by the guard with Server.Mount; undo and off go through Server.Guard.
const (
	PatternLearned  = "GET /api/learning/learned"
	PatternVersions = "GET /api/learning/learned/{id}/versions"
	PatternUndo     = "POST /api/learning/learned/{id}/undo"
	PatternOff      = "POST /api/learning/learned/{id}/off"
	PatternTeach    = "POST /api/learning/teach"
	PatternCounts   = "GET /api/learning/counts"
)

// Patterns lists every route Handler serves, the guarded ones last.
func Patterns() []string {
	return []string{PatternLearned, PatternVersions, PatternTeach, PatternCounts, PatternUndo, PatternOff}
}

// PageSize is how many learned entries one page of the learned list holds.
const PageSize = 50

// ErrNoPerson refuses a change no confirmed person asked for.
var ErrNoPerson = errors.New("this change needs a signed-in person who confirmed it")

// Deps is what Handler serves from. Tenant and Person may be nil: the tenant is then the default one and the person
// is the one step-up confirmed.
type Deps struct {
	Layer    hooks.Layer
	Versions hooks.Versions
	Switches learning.Switches
	Tally    Tally
	Teach    TeachStore
	Starter  Starter
	Clock    func() time.Time
	IDs      func() string
	Agents   func() []string
	Tenant   func(*http.Request) string
	Person   func(*http.Request) (string, bool)
}

// Handler serves the inbox's routes.
func Handler(d Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(PatternLearned, d.learned)
	mux.HandleFunc(PatternVersions, d.versions)
	mux.HandleFunc(PatternUndo, d.undo)
	mux.HandleFunc(PatternOff, d.off)
	mux.HandleFunc(PatternTeach, d.teach)
	mux.HandleFunc(PatternCounts, d.counts)
	return mux
}

func (d Deps) tenant(r *http.Request) string {
	if d.Tenant == nil {
		return runtenant.Default
	}
	return d.Tenant(r)
}

// confirmed names the person step-up confirmed for this very call; nobody else may change a learned entry.
func confirmed(r *http.Request) (string, bool) {
	signed, ok := stepup.SignedFrom(r.Context())
	return signed.Person, ok
}

// person names who asks for a teach: the guard's caller when it says, else the person step-up confirmed.
func (d Deps) person(r *http.Request) (string, bool) {
	if d.Person != nil {
		return d.Person(r)
	}
	return confirmed(r)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeSentence(w http.ResponseWriter, status int, sentence string) {
	writeJSON(w, status, map[string]string{"error": sentence})
}

// statusOf maps an error to the status the console reads it by.
func statusOf(err error) int {
	switch {
	case errors.Is(err, hooks.ErrBadRef), errors.Is(err, hooks.ErrNoEntry), errors.Is(err, hooks.ErrErased):
		return http.StatusNotFound
	case errors.Is(err, hooks.ErrFirstVersion), errors.Is(err, hooks.ErrConflict),
		errors.Is(err, learning.ErrSwitchedOff), errors.Is(err, learning.ErrNotEntitled):
		return http.StatusConflict
	case errors.Is(err, ErrNoPerson):
		return http.StatusUnauthorized
	case errors.Is(err, context.Canceled):
		return http.StatusServiceUnavailable
	}
	return http.StatusInternalServerError
}

// Unavailable is what a failure the console cannot act on says, so no store detail leaves the guard.
const Unavailable = "the learned entries could not be read or changed; try again"

func writeError(w http.ResponseWriter, err error) {
	status := statusOf(err)
	if status >= http.StatusInternalServerError {
		writeSentence(w, status, Unavailable)
		return
	}
	writeSentence(w, status, err.Error())
}
