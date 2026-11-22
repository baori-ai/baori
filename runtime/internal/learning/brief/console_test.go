package brief_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/brief"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
)

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil))
	return rec
}

// @obligation AC-78
// @obligation AC-80
// TestTheConsoleOffersTheBriefToDownloadAndShowsTheReport serves the brief as a Markdown attachment and the report.
func TestTheConsoleOffersTheBriefToDownloadAndShowsTheReport(t *testing.T) {
	d, lessons := deps(t)
	seedConsole(t, d, lessons)
	h := brief.Handler(d)
	checkDownload(t, h)
	for _, id := range []string{"L-data", missingLesson} {
		if got := get(h, "/api/learning/briefs/"+id).Code; got != 404 {
			t.Errorf("%s gave %d, want 404", id, got)
		}
	}
	report := get(h, "/api/learning/report")
	if report.Code != 200 || !strings.Contains(report.Body.String(), "2026-W47") {
		t.Errorf("the report is %d %q", report.Code, report.Body.String())
	}
}

// seedConsole keeps a ticket lesson, a data lesson and the cases the console reads.
func seedConsole(t *testing.T, d brief.Deps, lessons *learningtest.Lessons) {
	t.Helper()
	if err := lessons.Save(context.Background(), "default", learningLesson(toolLesson, learning.PathTicket)); err != nil {
		t.Fatal(err)
	}
	if err := lessons.Save(context.Background(), "default", learningLesson("L-data", learning.PathData)); err != nil {
		t.Fatal(err)
	}
	for _, c := range casesOf() {
		_ = d.Cases.Keep(context.Background(), "default", c)
	}
}

// checkDownload finds the ticket lesson's brief served as an attachment named for the lesson.
func checkDownload(t *testing.T, h http.Handler) {
	t.Helper()
	rec := get(h, "/api/learning/briefs/L-tool")
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/markdown") ||
		rec.Header().Get("Content-Disposition") != `attachment; filename="L-tool.md"` ||
		!strings.Contains(rec.Body.String(), exposingRun) {
		t.Errorf("the brief download is %d %v %q", rec.Code, rec.Header(), rec.Body.String())
	}
}

// @obligation AC-80
// TestTheReportRouteSaysWhenThereIsNoneOrItCannotBeRead covers the two refusals and a tenant chosen by the request.
func TestTheReportRouteSaysWhenThereIsNoneOrItCannotBeRead(t *testing.T) {
	d, _ := deps(t)
	d.Tenant = func(*http.Request) string { return "elsewhere" }
	d.Reports = reporter{}
	if got := get(brief.Handler(d), "/api/learning/report").Code; got != 404 {
		t.Errorf("no report gave %d", got)
	}
	d.Reports = reporter{err: errors.New("unreadable")}
	if got := get(brief.Handler(d), "/api/learning/report").Code; got != 500 {
		t.Errorf("an unreadable report gave %d", got)
	}
	if got := get(brief.Handler(d), "/api/learning/briefs/L-tool").Code; got != 404 {
		t.Errorf("another tenant's lesson gave %d", got)
	}
}
