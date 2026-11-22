package brief_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/builtin"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/brief"
	"github.com/baori-ai/baori/runtime/internal/learning/health"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const (
	toolLesson    = "L-tool"
	missingLesson = "L-nobody"
)

type ticketer struct {
	sent brief.Sent
	err  error
}

func (t ticketer) Send(context.Context, string, string) (brief.Sent, error) { return t.sent, t.err }

type reporter struct {
	weekly health.Weekly
	found  bool
	err    error
}

func (r reporter) Make(context.Context, string, time.Time) (health.Weekly, error) {
	return r.weekly, r.err
}

func (r reporter) Latest(context.Context, string) (health.Weekly, bool, error) {
	return r.weekly, r.found, r.err
}

func deps(t *testing.T) (brief.Deps, *learningtest.Lessons) {
	t.Helper()
	lessons, cases, approvals := learningtest.NewLessons(), learningtest.NewCases(), memory.New()
	proposed(t, lessons, approvals, "tool")
	for _, c := range casesOf() {
		if err := cases.Keep(context.Background(), "t", c); err != nil {
			t.Fatal(err)
		}
	}
	sent := brief.Sent{
		Ticket: learning.Ticket{State: "pending"}, Console: true, Reason: "no ticket system",
	}
	return brief.Deps{
		Lessons: lessons, Cases: cases, Answers: brief.Answerer{Lessons: lessons, Approvals: approvals},
		Tickets: ticketer{sent: sent},
		Reports: reporter{weekly: health.Weekly{Report: health.Report{Week: "2026-W47"}, Text: "text"}, found: true},
		Now:     func() time.Time { return created().Add(8 * 24 * time.Hour) },
	}, lessons
}

func call(t *testing.T, r *builtin.Registry, agent, tool string, input any) (any, error) {
	t.Helper()
	for _, found := range r.Tools() {
		if found.Name == tool {
			ctx := builtin.WithCaller(context.Background(), builtin.Caller{Tenant: "t", Agent: agent, Run: "run-momo"})
			return r.Call(ctx, found, input)
		}
	}
	t.Fatalf("no tool %s", tool)
	return nil, nil
}

func asMap(t *testing.T, value any) map[string]any {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var read map[string]any
	if err := json.Unmarshal(body, &read); err != nil {
		t.Fatal(err)
	}
	return read
}

// @obligation AC-78
// @obligation AC-81
// TestTheBriefToolsAreOfferedToMomoAlone registers the four tools and calls each as Momo and as another agent.
func TestTheBriefToolsAreOfferedToMomoAlone(t *testing.T) {
	d, lessons := deps(t)
	reg := builtin.New()
	if err := brief.Register(reg, d); err != nil {
		t.Fatal(err)
	}
	if err := brief.Register(reg, d); !errors.Is(err, builtin.ErrDuplicate) {
		t.Errorf("registering twice gave %v", err)
	}
	_, err := call(t, reg, refundsAgent, "lessons.brief", map[string]string{lessonField: toolLesson})
	if !errors.Is(err, builtin.ErrNotOffered) {
		t.Errorf("a customer agent reached a brief tool: %v", err)
	}
	if err := lessons.Save(context.Background(), "t", learningLesson("L-data", learning.PathData)); err != nil {
		t.Fatal(err)
	}
	checkBriefTools(t, reg)
	report := asMap(t, mustCall(t, reg, brief.Agent, "report.weekly", nil))
	if report["text"] != "text" {
		t.Errorf("the report tool gave %v", report)
	}
}

// checkBriefTools calls the brief, ticket and answered tools as Momo and reads each answer.
func checkBriefTools(t *testing.T, reg *builtin.Registry) {
	t.Helper()
	made := asMap(t, mustCall(t, reg, brief.Agent, "lessons.brief", map[string]string{lessonField: toolLesson}))
	if made[lessonField] != toolLesson || !strings.Contains(made["markdown"].(string), exposingRun) ||
		!strings.Contains(made["ticket"].(map[string]any)["summary"].(string), "[L-tool]") ||
		made["record"].(map[string]any)["version"] != float64(1) {
		t.Errorf("the brief tool gave %v", made)
	}
	ticket := asMap(t, mustCall(t, reg, brief.Agent, "lessons.ticket", map[string]string{lessonField: toolLesson}))
	if ticket["console"] != true || ticket["state"] != "pending" || ticket["reason"] != "no ticket system" {
		t.Errorf("the ticket tool gave %v", ticket)
	}
	answered := asMap(t, mustCall(t, reg, brief.Agent, "lessons.answered", json.RawMessage(`{"lesson":"L-tool"}`)))
	if answered["state"] != "not-answered" {
		t.Errorf("the answered tool gave %v", answered)
	}
}

func learningLesson(id string, path learning.Path) learning.Lesson {
	l := ticketLesson()
	l.ID, l.Path, l.Fingerprint = id, path, "f-"+id
	return l
}

func mustCall(t *testing.T, r *builtin.Registry, agent, tool string, input any) any {
	t.Helper()
	got, err := call(t, r, agent, tool, input)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// @obligation AC-78
// TestTheBriefToolsRefuseBadInputAndPassOnFailures covers a missing lesson input and each dependency failing.
func TestTheBriefToolsRefuseBadInputAndPassOnFailures(t *testing.T) {
	d, _ := deps(t)
	reg := builtin.New()
	if err := brief.Register(reg, d); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"lessons.brief", "lessons.ticket", "lessons.answered"} {
		if _, err := call(t, reg, brief.Agent, tool, map[string]string{}); err == nil {
			t.Errorf("%s took an input with no lesson", tool)
		}
	}
	_, err := call(t, reg, brief.Agent, "lessons.brief", map[string]string{lessonField: missingLesson})
	if !errors.Is(err, brief.ErrNoBrief) {
		t.Errorf("a missing lesson gave %v", err)
	}
	broken := errors.New("jira is down")
	d.Tickets, d.Reports = ticketer{err: broken}, reporter{err: broken}
	reg = builtin.New()
	if err := brief.Register(reg, d); err != nil {
		t.Fatal(err)
	}
	_, err = call(t, reg, brief.Agent, "lessons.ticket", map[string]string{lessonField: toolLesson})
	if !errors.Is(err, broken) {
		t.Errorf("a failing sender gave %v", err)
	}
	if _, err := call(t, reg, brief.Agent, "report.weekly", nil); !errors.Is(err, broken) {
		t.Errorf("a failing report gave %v", err)
	}
	if _, err := call(t, reg, brief.Agent, "lessons.answered", map[string]string{lessonField: missingLesson}); err == nil {
		t.Error("an unknown lesson was settled")
	}
}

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

type failing struct {
	learning.LessonStore
	setState, refuse bool
}

func (f failing) SetState(ctx context.Context, tenant, id string, from, to learning.State) (bool, error) {
	if f.setState {
		return false, errors.New("cannot move")
	}
	return f.LessonStore.SetState(ctx, tenant, id, from, to)
}

func (f failing) Refuse(ctx context.Context, tenant string, r learning.Refusal) error {
	if f.refuse {
		return errors.New("cannot refuse")
	}
	return f.LessonStore.Refuse(ctx, tenant, r)
}

type noCases struct{ learning.CaseStore }

func (noCases) Cases(context.Context, string, string, string, int) ([]learning.Case, error) {
	return nil, errors.New("cases unreadable")
}

// @obligation AC-78
// @obligation AC-81
// TestFailuresOfTheStoresAreReportedNotHidden covers a lesson that cannot move or be refused, cases that cannot be
// read, a case that is not JSON and the clock defaulting.
func TestFailuresOfTheStoresAreReportedNotHidden(t *testing.T) {
	d, lessons := deps(t)
	approvals := memory.New()
	proposed(t, lessons, approvals, "move")
	checkSettleFailures(t, lessons, approvals)
	d.Cases = noCases{d.Cases}
	if _, err := d.Cases.Cases(context.Background(), "", "", "", 0); err == nil {
		t.Fatal("the failing cases did not fail")
	}
	checkUnreadableCases(t, &d)
	checkUnreadableRecord(t)
	d.Now = nil
	reg := builtin.New()
	if err := brief.Register(reg, d); err != nil {
		t.Fatal(err)
	}
	if _, err := call(t, reg, brief.Agent, "lessons.answered", map[string]string{lessonField: toolLesson}); err != nil {
		t.Errorf("the real clock settled with %v", err)
	}
}

// checkSettleFailures finds a settle refused when the lesson cannot move and when its refusal cannot be kept.
func checkSettleFailures(t *testing.T, lessons *learningtest.Lessons, approvals *memory.Store) {
	t.Helper()
	ctx := context.Background()
	moving := brief.Answerer{Lessons: failing{LessonStore: lessons, setState: true}, Approvals: approvals}
	if _, err := moving.Settle(ctx, "t", "L-move", created().Add(8*24*time.Hour)); err == nil {
		t.Error("a lesson that cannot move was settled")
	}
	held, _ := approvals.Approval("apr-move")
	answer := store.Answer{By: "o", Decision: store.ApprovalDeclined, At: created(), Revision: held.Revision}
	_, _ = approvals.AnswerApproval("apr-move", answer)
	refusing := brief.Answerer{Lessons: failing{LessonStore: lessons, refuse: true}, Approvals: approvals}
	if _, err := refusing.Settle(ctx, "t", "L-move", created()); err == nil {
		t.Error("a refusal that cannot be kept was settled")
	}
}

// checkUnreadableCases finds a brief refused when its cases cannot be read, over the tool and the route.
func checkUnreadableCases(t *testing.T, d *brief.Deps) {
	t.Helper()
	reg := builtin.New()
	if err := brief.Register(reg, *d); err != nil {
		t.Fatal(err)
	}
	if _, err := call(t, reg, brief.Agent, "lessons.brief", map[string]string{lessonField: toolLesson}); err == nil {
		t.Error("unreadable cases still made a brief")
	}
	if got := get(brief.Handler(*d), "/api/learning/briefs/L-tool").Code; got != 404 && got != 500 {
		t.Errorf("unreadable cases gave %d", got)
	}
	d.Tenant = func(*http.Request) string { return "t" }
	if got := get(brief.Handler(*d), "/api/learning/briefs/L-tool").Code; got != 500 {
		t.Errorf("unreadable cases gave %d, want 500", got)
	}
}

// checkUnreadableRecord finds a case that is not JSON refused from the record and kept in the Claude Code brief.
func checkUnreadableRecord(t *testing.T) {
	t.Helper()
	bad := learning.Brief{Lesson: "L-x", Cases: []learning.Case{{Run: "r", Input: json.RawMessage(`{`)}}}
	if _, err := brief.Document(bad); err == nil {
		t.Error("a case that is not JSON made a record")
	}
	if text := brief.ClaudeCode(bad); !strings.Contains(text, "{") {
		t.Errorf("a case that is not JSON was lost: %q", text)
	}
}
