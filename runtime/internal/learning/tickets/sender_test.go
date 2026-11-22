package tickets_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	"github.com/baori-ai/baori/runtime/internal/learning/tickets"
)

// @obligation AC-77
// TestTheSenderReadsEachAnswerShapeAndRefusesWhatHoldsNoIssue covers answers as text, bytes, raw JSON and maps, an
// answer with no key, a missing tool, labels the create tool declares and the address of an issue.
func TestTheSenderReadsEachAnswerShapeAndRefusesWhatHoldsNoIssue(t *testing.T) {
	told := []map[string]any{}
	j := &jira{}
	s := sender(j, &told)
	s.Tools, s.Site, s.CreateTool, s.SearchTool, s.IssueType = toolbox(true), "https://desk.example", " ", "", "Bug"
	checkLabelledCreate(t, &s, j, &told)
	checkAnswerShapes(t, &s, j)
	checkMissingTools(t, &s, j)
	checkNoHostAndBrokenSchema(t, &s, j)
	checkFailedSearchIsTold(t, &s, j, &told)
}

// checkLabelledCreate finds the create that declares labels carrying the lesson id, its address and the call told.
func checkLabelledCreate(t *testing.T, s *tickets.Sender, j *jira, told *[]map[string]any) {
	t.Helper()
	made, err := s.Create(context.Background(), learning.Brief{Lesson: lessonID, Title: "t", Acceptance: []string{"a"}})
	if err != nil || made.URL != "https://desk.example/browse/PROJ-8" || len(j.issues[0].labels) != 1 {
		t.Errorf("a create with labels gave %+v %v, %+v", made, err, j.issues)
	}
	if len(*told) != 1 || (*told)[0]["outcome"] != "executed" || (*told)[0]["tool"] != createToolKey ||
		(*told)[0]["hash"] != "sha256:c" {
		t.Errorf("the call was told as %v", *told)
	}
}

// checkAnswerShapes finds each answer shape read as the key it holds, and each answer with no key refused.
func checkAnswerShapes(t *testing.T, s *tickets.Sender, j *jira) {
	t.Helper()
	ctx := context.Background()
	for name, answer := range map[string]any{
		"string": `{"key":"P-1"}`, "bytes": []byte(`{"key":"P-1"}`), "raw": json.RawMessage(`{"key":"P-1"}`),
		"map": map[string]any{keyField: "P-1"},
	} {
		j.answer = func(map[string]any) any { return answer }
		if got, err := s.Create(ctx, learning.Brief{Lesson: lessonID}); err != nil || got.Key != "P-1" {
			t.Errorf("%s answer gave %+v %v", name, got, err)
		}
	}
	for name, answer := range map[string]any{
		"not json": "{", "a number": 7, "no key": map[string]any{"id": "1"},
		"text without a key": map[string]any{textField: `{"id":"1"}`},
	} {
		j.answer = func(map[string]any) any { return answer }
		if _, err := s.Create(ctx, learning.Brief{Lesson: lessonID}); !errors.Is(err, tickets.ErrNoAnswer) {
			t.Errorf("%s answer gave %v", name, err)
		}
	}
	j.answer = func(map[string]any) any { return map[string]any{"issues": []any{map[string]any{"id": "1"}}} }
	if _, _, err := s.Find(ctx, lessonID); !errors.Is(err, tickets.ErrNoAnswer) {
		t.Errorf("a found issue with no key gave %v", err)
	}
}

// checkMissingTools finds a create and a search refused when their tools are not in the table.
func checkMissingTools(t *testing.T, s *tickets.Sender, j *jira) {
	t.Helper()
	ctx := context.Background()
	j.answer = nil
	s.Tools = &connections.Tools{}
	if _, err := s.Create(ctx, learning.Brief{}); !errors.Is(err, tickets.ErrToolMissing) {
		t.Errorf("a missing create tool gave %v", err)
	}
	if _, _, err := s.Find(ctx, lessonID); !errors.Is(err, tickets.ErrToolMissing) {
		t.Errorf("a missing search tool gave %v", err)
	}
}

// checkNoHostAndBrokenSchema finds an answer with no host given no address, and a create tool whose schema cannot be
// read still creating.
func checkNoHostAndBrokenSchema(t *testing.T, s *tickets.Sender, j *jira) {
	t.Helper()
	ctx := context.Background()
	s.Tools, s.Site = toolbox(false), ""
	j.answer = func(map[string]any) any { return map[string]any{keyField: "P-2", "self": "::"} }
	if got, _ := s.Create(ctx, learning.Brief{Lesson: lessonID}); got.URL != "" {
		t.Errorf("an address with no host gave %q", got.URL)
	}
	broken := connections.Tool{Name: createTool, Input: json.RawMessage(`[`)}
	s.Tools = &connections.Tools{Tools: map[string]connections.Tool{createToolKey: broken}}
	if _, err := s.Create(ctx, learning.Brief{Lesson: lessonID}); err != nil {
		t.Errorf("a create tool whose schema cannot be read gave %v", err)
	}
}

// checkFailedSearchIsTold finds a failing search failing and told as failed, the last call told.
func checkFailedSearchIsTold(t *testing.T, s *tickets.Sender, j *jira, told *[]map[string]any) {
	t.Helper()
	j.answer, j.failSearch = nil, true
	s.Tools = toolbox(false)
	_, _, err := s.Find(context.Background(), lessonID)
	if err == nil || (*told)[len(*told)-1]["outcome"] != "failed" {
		t.Errorf("a failing search gave %v", err)
	}
}

type brokenLessons struct{ learning.LessonStore }

func (brokenLessons) Lesson(context.Context, string, string) (learning.Lesson, bool, error) {
	return learning.Lesson{}, false, errors.New("unreadable")
}

func (brokenLessons) SetState(context.Context, string, string, learning.State, learning.State) (bool, error) {
	return false, errors.New("cannot move")
}

type brokenStore struct {
	*fakeStore
	get, byKey, ship bool
}

func (b brokenStore) Get(ctx context.Context, tenant, lesson string) (learning.Ticket, bool, error) {
	if b.get {
		return learning.Ticket{}, false, errors.New("unreadable")
	}
	return b.fakeStore.Get(ctx, tenant, lesson)
}

func (b brokenStore) ByKey(ctx context.Context, tenant, connection, key string) (learning.Ticket, bool, error) {
	if b.byKey {
		return learning.Ticket{}, false, errors.New("unreadable")
	}
	return b.fakeStore.ByKey(ctx, tenant, connection, key)
}

func (b brokenStore) MarkShipped(ctx context.Context, tenant, lesson string, at time.Time) (bool, error) {
	if b.ship {
		return false, errors.New("cannot ship")
	}
	return b.fakeStore.MarkShipped(ctx, tenant, lesson, at)
}

// @obligation AC-77
// @obligation AC-79
// TestFailingStoresAreReportedAndNeverHideATicket covers each store read or write failing in the outbox and the hook.
func TestFailingStoresAreReportedAndNeverHideATicket(t *testing.T) {
	ctx := context.Background()
	o, store, _ := outbox(t, &jira{})
	o.Now = nil
	o.Store = brokenStore{fakeStore: store, get: true}
	if _, err := o.Send(ctx, "t", lessonID); err == nil {
		t.Error("an unreadable ticket row was passed over")
	}
	o.Store = store
	good := o.Lessons
	o.Lessons = brokenLessons{good}
	if _, err := o.Send(ctx, "t", lessonID); err == nil {
		t.Error("an unreadable lesson was passed over")
	}
	o.Lessons = good
	o.Sender, o.Cases = nil, nil
	store.failing = 1
	if _, err := o.Send(ctx, "t", lessonID); err == nil {
		t.Error("a pending ticket that could not be kept was reported kept")
	}
	hook := tickets.Hook{Lessons: good, Store: brokenStore{fakeStore: store, byKey: true}, Connection: jiraConn}
	noID := webhook("jira:issue_updated", "To Do", "Done", "no id", nil)
	if _, err := hook.Receive(ctx, "t", noID); err == nil {
		t.Error("an unreadable key lookup was passed over")
	}
	hook = tickets.Hook{Lessons: brokenLessons{good}, Store: store, Connection: jiraConn}
	bracketed := webhook("jira:issue_updated", "To Do", "Done", "["+lessonID+"]", nil)
	if _, err := hook.Receive(ctx, "t", bracketed); err == nil {
		t.Error("a lesson that cannot move was reported shipped")
	}
	hook = tickets.Hook{Lessons: good, Store: brokenStore{fakeStore: store, ship: true}, Connection: jiraConn}
	if _, err := hook.Receive(ctx, "t", bracketed); err == nil {
		t.Error("a ticket that cannot be marked was reported shipped")
	}
}

// @obligation AC-78
// TestACreateThatCannotMakeABriefStaysPending covers a lesson whose cases cannot be read.
func TestACreateThatCannotMakeABriefStaysPending(t *testing.T) {
	o, _, _ := outbox(t, &jira{})
	o.Cases = learningtest.NewCases()
	l, _, _ := o.Lessons.Lesson(context.Background(), "t", lessonID)
	l.ID, l.Fingerprint = "L-other", "f-other"
	if err := o.Lessons.Save(context.Background(), "t", l); err != nil {
		t.Fatal(err)
	}
	sent, err := o.Send(context.Background(), "t", "L-other")
	if err != nil || sent.Ticket.State != learning.TicketCreated {
		t.Errorf("a lesson with no cases gave %+v %v", sent, err)
	}
}
