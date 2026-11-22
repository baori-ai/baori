// Package board is the data of the See board for the console: the picture by group, kind and state, the problems
// (stuck things with their age in days, happenings no agent handles, join flags), the happenings queued until intake
// files them, and the status the console and Egret read. Every route here only reads the picture; nothing on it
// changes anything. The status carries ids, codes, counts and times only, never a business value.
package board

import (
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/jsonanswer"
)

// The three routes the board serves, each a GET.
const (
	PatternBoard  = "GET /api/brain/board"
	PatternThings = "GET /api/brain/things"
	PatternStatus = "GET /api/brain/status"
)

// Patterns lists the routes Handler serves, for Server.Mount.
func Patterns() []string {
	return []string{PatternBoard, PatternThings, PatternStatus}
}

// MaxRows is the most stuck rows and unhandled rows one board answer carries; the counts beside them stay whole.
const MaxRows = 100

// Deps is what the board reads: the picture, the settings that name the kinds, the tenant a request is for, the
// clock, and what the status says about the install.
type Deps struct {
	Picture   brain.Picture
	Settings  brain.Settings
	Tenant    func(*http.Request) string
	Now       func() time.Time
	Version   string
	Installed bool
}

// Handler serves the board, the things and the status of the tenant each request is for.
func Handler(d Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(PatternBoard, d.board)
	mux.HandleFunc(PatternThings, d.things)
	mux.HandleFunc(PatternStatus, d.status)
	return mux
}

const unreadable = "the picture could not be read"

func (d Deps) board(w http.ResponseWriter, r *http.Request) {
	tenant, now := d.Tenant(r), d.Now()
	measures, err := d.Picture.Measures(r.Context(), tenant, now)
	if err != nil {
		cannotRead(w)
		return
	}
	stuck, err := d.Picture.Stuck(r.Context(), tenant, now)
	if err != nil {
		cannotRead(w)
		return
	}
	unhandled, err := d.Picture.Unhandled(r.Context(), tenant)
	if err != nil {
		cannotRead(w)
		return
	}
	jsonanswer.Write(w, http.StatusOK, Compose(d.Settings, measures, stuck, unhandled))
}

func (d Deps) things(w http.ResponseWriter, r *http.Request) {
	q := brain.Query{
		Group:  brain.Group(r.URL.Query().Get("group")),
		Kind:   r.URL.Query().Get("kind"),
		State:  r.URL.Query().Get("state"),
		Cursor: r.URL.Query().Get("cursor"),
	}
	if q.Group != "" && !knownGroup(q.Group) {
		jsonanswer.Write(w, http.StatusBadRequest, jsonanswer.Sentence("the group is not one of the eight"))
		return
	}
	found, next, err := d.Picture.Things(r.Context(), d.Tenant(r), q)
	if err != nil {
		cannotRead(w)
		return
	}
	jsonanswer.Write(w, http.StatusOK, ThingsPage{Things: thingsOf(found), Next: next})
}

func (d Deps) status(w http.ResponseWriter, r *http.Request) {
	measures, err := d.Picture.Measures(r.Context(), d.Tenant(r), d.Now())
	jsonanswer.Write(w, http.StatusOK, statusOf(d, measures, err))
}

func cannotRead(w http.ResponseWriter) {
	jsonanswer.Write(w, http.StatusInternalServerError, jsonanswer.Sentence(unreadable))
}

func knownGroup(g brain.Group) bool {
	for _, one := range brain.Groups() {
		if one == g {
			return true
		}
	}
	return false
}
