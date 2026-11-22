package brief

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

// The patterns this package's handler serves; the guard mounts the handler on each.
const (
	PatternBrief  = "GET /api/learning/briefs/{lesson}"
	PatternReport = "GET /api/learning/report"
)

var errNoLessonInput = errors.New("lesson is required")

// ErrNoBrief marks a lesson that is not found or does not leave as a ticket.
var ErrNoBrief = errors.New("no brief for that lesson")

const defaultTenant = "default"

// Make makes the brief of a lesson with its exposing cases and the good cases kept.
func Make(
	ctx context.Context, lessons learning.LessonStore, cases learning.CaseStore, tenant, id string,
) (learning.Brief, error) {
	l, found, err := lessons.Lesson(ctx, tenant, id)
	if err != nil {
		return learning.Brief{}, err
	}
	if !found {
		return learning.Brief{}, errors.Join(ErrNoBrief, errors.New("no lesson "+id))
	}
	held := []learning.Case{}
	for _, sort := range []string{learning.SortExposing, learning.SortKept} {
		more, err := cases.Cases(ctx, tenant, l.Agent, sort, caseLimit)
		if err != nil {
			return learning.Brief{}, err
		}
		held = append(held, more...)
	}
	return Build(l, held)
}

func (d Deps) briefOf(ctx context.Context, tenant, id string) (learning.Brief, error) {
	return Make(ctx, d.Lessons, d.Cases, tenant, id)
}

const caseLimit = 10

// Handler serves the brief of a lesson as a Markdown download and the newest weekly report as JSON.
func Handler(d Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(PatternBrief, d.serveBrief)
	mux.HandleFunc(PatternReport, d.serveReport)
	return mux
}

func (d Deps) tenantFor(r *http.Request) string {
	if d.Tenant == nil {
		return defaultTenant
	}
	return d.Tenant(r)
}

func (d Deps) serveBrief(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("lesson")
	b, err := d.briefOf(r.Context(), d.tenantFor(r), id)
	if err != nil {
		refuse(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+id+`.md"`)
	_, _ = w.Write([]byte(ClaudeCode(b)))
}

func (d Deps) serveReport(w http.ResponseWriter, r *http.Request) {
	weekly, found, err := d.Reports.Latest(r.Context(), d.tenantFor(r))
	if err != nil {
		http.Error(w, `{"code":"report-unreadable"}`, http.StatusInternalServerError)
		return
	}
	if !found {
		http.Error(w, `{"code":"no-report"}`, http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(weekly)
}

func refuse(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrNoBrief) || errors.Is(err, ErrNotATicketLesson) {
		http.Error(w, `{"code":"no-brief"}`, http.StatusNotFound)
		return
	}
	http.Error(w, `{"code":"brief-unreadable"}`, http.StatusInternalServerError)
}
