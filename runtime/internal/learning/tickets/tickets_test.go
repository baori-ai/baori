package tickets_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	"github.com/baori-ai/baori/runtime/internal/learning/tickets"
)

const (
	lessonID      = "L-01J8ZQ4V7W3N5X9R2T6Y8B0C1D"
	refundsAgent  = "refunds"
	jiraConn      = "jira"
	createTool    = "createJiraIssue"
	textField     = "text"
	keyField      = "key"
	firstKey      = "PROJ-8"
	firstURL      = "https://acme.atlassian.net/browse/PROJ-8"
	createToolKey = "jira/createJiraIssue"
)

func epoch() time.Time { return time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC) }

type issue struct {
	key, summary, description string
	labels                    []string
}

type jira struct {
	mu          sync.Mutex
	issues      []issue
	creates     int
	failCreates int
	failSearch  bool
	answer      func(map[string]any) any
}

var labelQuery = regexp.MustCompile(`labels = "([^"]+)"`)

func (j *jira) Call(_ context.Context, tool connections.Tool, input any) (any, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	in := input.(map[string]any)
	if j.answer != nil {
		return j.answer(in), nil
	}
	switch tool.Name {
	case createTool:
		return j.create(in)
	case "searchJiraIssuesUsingJql":
		return j.search(in)
	}
	return nil, errors.New("no such tool")
}

// create files the issue the input describes, or fails while the test asks it to.
func (j *jira) create(in map[string]any) (any, error) {
	j.creates++
	if j.failCreates > 0 {
		j.failCreates--
		return nil, errors.New("jira is unavailable")
	}
	made := issue{
		key:         fmt.Sprintf("PROJ-%d", len(j.issues)+8),
		summary:     in["summary"].(string),
		description: in["description"].(string),
	}
	if labels, ok := in["labels"].([]string); ok {
		made.labels = labels
	}
	j.issues = append(j.issues, made)
	body := fmt.Sprintf(`{"id":"1","key":%q,"self":"https://acme.atlassian.net/rest/api/3/issue/1"}`, made.key)
	return map[string]any{textField: body}, nil
}

// search lists the issues whose summary or labels hold the lesson id the JQL asks for.
func (j *jira) search(in map[string]any) (any, error) {
	if j.failSearch {
		return nil, errors.New("jira search is unavailable")
	}
	wanted := labelQuery.FindStringSubmatch(in["jql"].(string))[1]
	found := []any{}
	for _, held := range j.issues {
		if strings.Contains(held.summary, wanted) || contains(held.labels, wanted) {
			found = append(found, map[string]any{keyField: held.key})
		}
	}
	return map[string]any{textField: mustJSON(map[string]any{"issues": found})}, nil
}

func contains(held []string, wanted string) bool {
	for _, one := range held {
		if one == wanted {
			return true
		}
	}
	return false
}

func mustJSON(v any) string {
	body, _ := json.Marshal(v)
	return string(body)
}

func toolbox(withLabels bool) *connections.Tools {
	schema := `{"type":"object","properties":{"summary":{"type":"string"}}}`
	if withLabels {
		schema = `{"type":"object","properties":{"summary":{"type":"string"},"labels":{"type":"array"}}}`
	}
	return &connections.Tools{Format: 1, Tools: map[string]connections.Tool{
		createToolKey: {
			Connection: jiraConn, Name: createTool, Access: "write", Input: json.RawMessage(schema), Hash: "sha256:c",
		},
		"jira/searchJiraIssuesUsingJql": {
			Connection: jiraConn, Name: "searchJiraIssuesUsingJql", Access: "read", Input: json.RawMessage(`{}`),
		},
	}}
}

func sender(j *jira, told *[]map[string]any) tickets.Sender {
	return tickets.Sender{
		Connection: jiraConn, Tools: toolbox(false), Caller: j, CloudID: "cloud", Project: "PROJ",
		Tell: func(v map[string]any) { *told = append(*told, v) },
	}
}

type fakeStore struct {
	mu      sync.Mutex
	rows    map[string]learning.Ticket
	failing int
}

func newStore() *fakeStore { return &fakeStore{rows: map[string]learning.Ticket{}} }

func (s *fakeStore) Save(_ context.Context, _ string, t learning.Ticket, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failing > 0 {
		s.failing--
		return errors.New("the run database is unreachable")
	}
	if s.rows[t.Lesson].State == learning.TicketShipped {
		return nil
	}
	s.rows[t.Lesson] = t
	return nil
}

func (s *fakeStore) Get(_ context.Context, _, lesson string) (learning.Ticket, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.rows[lesson]
	return t, ok, nil
}

func (s *fakeStore) ByKey(_ context.Context, _, connection, key string) (learning.Ticket, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.rows {
		if t.Connection == connection && t.Key == key {
			return t, true, nil
		}
	}
	return learning.Ticket{}, false, nil
}

func (s *fakeStore) MarkShipped(_ context.Context, _, lesson string, _ time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.rows[lesson]
	if t.State != learning.TicketCreated {
		return false, nil
	}
	t.State = learning.TicketShipped
	s.rows[lesson] = t
	return true, nil
}

func approvedLesson(t *testing.T) (*learningtest.Lessons, *learningtest.Cases) {
	t.Helper()
	lessons, cases := learningtest.NewLessons(), learningtest.NewCases()
	err := lessons.Save(context.Background(), "t", learning.Lesson{
		ID: lessonID, Agent: refundsAgent, AgentVersion: "2.3.0", Kind: learning.KindPrompt, Path: learning.PathTicket,
		Text: "Ask for the order number first.", Target: "quote", Expects: learning.MeasureWorks, Fingerprint: "f-1",
		State:    learning.StateApproved,
		Evidence: learning.Evidence{Reason: "approver-changed", Rationale: "changed in 4 of 9"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []learning.Case{
		{Agent: refundsAgent, Run: "run_exposing", Sort: learning.SortExposing, Input: json.RawMessage(`{"order":""}`)},
		{Agent: refundsAgent, Run: "run_kept", Sort: learning.SortKept, Input: json.RawMessage(`{"order":"1042"}`)},
	} {
		if err := cases.Keep(context.Background(), "t", c); err != nil {
			t.Fatal(err)
		}
	}
	return lessons, cases
}

func outbox(t *testing.T, j *jira) (tickets.Outbox, *fakeStore, *[]string) {
	t.Helper()
	lessons, cases := approvedLesson(t)
	store, said, told := newStore(), []string{}, []map[string]any{}
	return tickets.Outbox{
		Lessons: lessons, Cases: cases, Store: store, Sender: sender(j, &told), Connection: jiraConn, Now: epoch,
	}, store, &said
}

// @obligation AC-77
// TestOneTicketPerLesson sends a lesson to a Jira that fails once then works, and to one that already holds an issue
// with the lesson id, and finds one ticket each, with the cases attached, found by a search before any create.
func TestOneTicketPerLesson(t *testing.T) {
	flaky := &jira{failCreates: 1}
	o, store, said := outbox(t, flaky)
	checkFailingCreate(t, &o)
	checkRetryCreates(t, &o)
	third, _ := o.Send(context.Background(), "t", lessonID)
	if third.Ticket.Key != firstKey || flaky.creates != 2 || len(flaky.issues) != 1 {
		t.Errorf("a third send made another: %d creates, %d issues", flaky.creates, len(flaky.issues))
	}
	checkMadeTicket(t, flaky.issues[0], store, *said)
	held := &jira{issues: []issue{{key: "PROJ-3", summary: "[" + lessonID + "] earlier"}}}
	again, _, _ := outbox(t, held)
	got, err := again.Send(context.Background(), "t", lessonID)
	if err != nil || got.Ticket.Key != "PROJ-3" || held.creates != 0 {
		t.Errorf("an issue already there gave %+v %v with %d creates", got, err, held.creates)
	}
}

// checkFailingCreate finds the first send, with a create that fails, left pending on the console with the reason.
func checkFailingCreate(t *testing.T, o *tickets.Outbox) {
	t.Helper()
	first, err := o.Send(context.Background(), "t", lessonID)
	if err != nil || !first.Console || first.Ticket.State != learning.TicketPending || first.Ticket.Attempts != 1 ||
		!strings.Contains(first.Reason, "jira is unavailable") {
		t.Fatalf("a failing create gave %+v %v", first, err)
	}
}

// checkRetryCreates finds the retry made as a ticket with the next key and its address.
func checkRetryCreates(t *testing.T, o *tickets.Outbox) {
	t.Helper()
	second, err := o.Send(context.Background(), "t", lessonID)
	if err != nil || second.Console || second.Ticket.State != learning.TicketCreated || second.Ticket.Key != firstKey ||
		second.Ticket.Attempts != 2 || second.Ticket.URL != firstURL {
		t.Fatalf("the retry gave %+v %v", second, err)
	}
}

// checkMadeTicket finds the one issue carrying the lesson id and both runs, the ticket kept created and nothing said.
func checkMadeTicket(t *testing.T, made issue, store *fakeStore, said []string) {
	t.Helper()
	if !strings.Contains(made.summary, lessonID) || !strings.Contains(made.description, "run_exposing") ||
		!strings.Contains(made.description, "run_kept") || store.rows[lessonID].State != learning.TicketCreated ||
		len(said) != 0 {
		t.Errorf("the ticket is %+v, kept %+v, said %v", made, store.rows[lessonID], said)
	}
}

// @obligation AC-77
// TestARetryAfterALostSaveFindsTheTicketItMade covers the create that worked while the run database failed.
func TestARetryAfterALostSaveFindsTheTicketItMade(t *testing.T) {
	j := &jira{}
	o, store, _ := outbox(t, j)
	store.failing = 1
	if _, err := o.Send(context.Background(), "t", lessonID); err == nil {
		t.Fatal("a lost save was not reported")
	}
	got, err := o.Send(context.Background(), "t", lessonID)
	if err != nil || got.Ticket.Key != firstKey || j.creates != 1 || len(j.issues) != 1 {
		t.Errorf("the retry gave %+v %v, %d creates", got, err, j.creates)
	}
}

// @obligation AC-77
// TestTheSenderPassesTheSharedTicketRules runs the rules every ticket sender keeps over the Jira sender.
func TestTheSenderPassesTheSharedTicketRules(t *testing.T) {
	learningtest.Run(t, learningtest.Harness{Tickets: func(*testing.T) learning.TicketSender {
		told := []map[string]any{}
		return sender(&jira{}, &told)
	}})
}

// @obligation AC-78
// TestNoTicketSystemFallsBackToTheConsole sends with no connection, with a search that fails and with a create that
// keeps failing, and finds the ticket pending each time, then made when a system answers.
func TestNoTicketSystemFallsBackToTheConsole(t *testing.T) {
	j := &jira{failSearch: true, failCreates: 4}
	o, store, _ := outbox(t, j)
	sender := o.Sender
	o.Sender = nil
	checkNoConnection(t, &o, store)
	o.Sender = sender
	blind, _ := o.Send(context.Background(), "t", lessonID)
	if !blind.Console || j.creates != 0 || blind.Ticket.Attempts != 2 {
		t.Errorf("a failed search still created: %+v, %d creates", blind, j.creates)
	}
	j.failSearch = false
	checkFailingCreatesStayPending(t, &o, store)
	done, _ := o.Send(context.Background(), "t", lessonID)
	if done.Console || done.Ticket.State != learning.TicketCreated {
		t.Errorf("the system answering gave %+v", done)
	}
}

// checkNoConnection finds the first send with no sender left pending on the console, with the reason it gave.
func checkNoConnection(t *testing.T, o *tickets.Outbox, store *fakeStore) {
	t.Helper()
	first, err := o.Send(context.Background(), "t", lessonID)
	if err != nil || !first.Console || first.Reason != tickets.NoConnection || first.Ticket.Connection != "console" ||
		store.rows[lessonID].State != learning.TicketPending {
		t.Fatalf("no connection gave %+v %v", first, err)
	}
}

// checkFailingCreatesStayPending finds four failing creates each left on the console, and the ticket pending after six
// tries in all.
func checkFailingCreatesStayPending(t *testing.T, o *tickets.Outbox, store *fakeStore) {
	t.Helper()
	for range 4 {
		if sent, _ := o.Send(context.Background(), "t", lessonID); !sent.Console {
			t.Fatalf("a failing create left the console: %+v", sent)
		}
	}
	if store.rows[lessonID].State != learning.TicketPending || store.rows[lessonID].Attempts != 6 {
		t.Errorf("the ticket is %+v, want pending after 6 tries", store.rows[lessonID])
	}
}

// @obligation AC-78
// TestOnlyAnApprovedAgentChangeMakesATicket refuses a lesson that is missing, data, or not approved.
func TestOnlyAnApprovedAgentChangeMakesATicket(t *testing.T) {
	o, _, _ := outbox(t, &jira{})
	ctx := context.Background()
	if _, err := o.Send(ctx, "t", "L-nobody"); !errors.Is(err, tickets.ErrNotApproved) {
		t.Errorf("a missing lesson gave %v", err)
	}
	for name, change := range map[string]func(*learning.Lesson){
		"data":     func(l *learning.Lesson) { l.Path = learning.PathData; l.Fingerprint = "f-d" },
		"proposed": func(l *learning.Lesson) { l.State = learning.StateProposed; l.Fingerprint = "f-p" },
	} {
		l, _, _ := o.Lessons.Lesson(ctx, "t", lessonID)
		l.ID = "L-" + name
		change(&l)
		if err := o.Lessons.Save(ctx, "t", l); err != nil {
			t.Fatal(err)
		}
		if _, err := o.Send(ctx, "t", l.ID); !errors.Is(err, tickets.ErrNotApproved) {
			t.Errorf("%s gave %v", name, err)
		}
	}
}

// @obligation AC-79
// TestShippedIsMarkedOnce delivers the done transition twice and then a reopen, and finds the lesson shipped once.
func TestShippedIsMarkedOnce(t *testing.T) {
	j := &jira{}
	o, store, _ := outbox(t, j)
	if _, err := o.Send(context.Background(), "t", lessonID); err != nil {
		t.Fatal(err)
	}
	hook := tickets.Hook{Lessons: o.Lessons, Store: store, Connection: jiraConn, Now: epoch}
	checkDoneShipsOnce(t, hook)
	reopen := webhook("jira:issue_updated", "Done", "In Progress", "["+lessonID+"] refunds", nil)
	if got, _ := hook.Receive(context.Background(), "t", reopen); got.Shipped || got.Ignored != tickets.IgnoredNotDone {
		t.Errorf("the reopen gave %+v", got)
	}
	l, _, _ := o.Lessons.Lesson(context.Background(), "t", lessonID)
	if l.State != learning.StateShipped || store.rows[lessonID].State != learning.TicketShipped {
		t.Errorf("the lesson is %s and its ticket %s", l.State, store.rows[lessonID].State)
	}
}

// checkDoneShipsOnce finds the first done delivery shipping the lesson and the repeat of it ignored as already shipped.
func checkDoneShipsOnce(t *testing.T, hook tickets.Hook) {
	t.Helper()
	done := webhook("jira:issue_updated", "In Progress", "Done", "["+lessonID+"] refunds", nil)
	first, err := hook.Receive(context.Background(), "t", done)
	if err != nil || !first.Shipped || first.Lesson != lessonID {
		t.Fatalf("the first delivery gave %+v %v", first, err)
	}
	second, err := hook.Receive(context.Background(), "t", done)
	if err != nil || second.Shipped || second.Ignored != tickets.IgnoredAlready {
		t.Errorf("the repeat gave %+v %v", second, err)
	}
}

func webhook(event, from, to, summary string, labels []string) []byte {
	return webhookOf("PROJ-9", event, from, to, summary, labels)
}

func webhookOf(key, event, from, to, summary string, labels []string) []byte {
	category := "indeterminate"
	if to == "Done" || to == "Finished" || to == "Shipped to prod" {
		category = "done"
	}
	status := map[string]any{"name": to, "statusCategory": map[string]any{keyField: category}}
	fields := map[string]any{"summary": summary, "labels": labels, "status": status}
	body, _ := json.Marshal(map[string]any{
		"webhookEvent": event,
		"issue":        map[string]any{keyField: key, "fields": fields},
		"changelog":    map[string]any{"items": []map[string]any{{"field": "status", "fromString": from, "toString": to}}},
	})
	return body
}

// @obligation AC-79
// TestTheWebhookIsMatchedByLabelSummaryOrKeyAndOtherDeliveriesAreIgnored covers each way a ticket is matched and each
// delivery that is not a ship.
func TestTheWebhookIsMatchedByLabelSummaryOrKeyAndOtherDeliveriesAreIgnored(t *testing.T) {
	o, store, _ := outbox(t, &jira{})
	if _, err := o.Send(context.Background(), "t", lessonID); err != nil {
		t.Fatal(err)
	}
	hook := tickets.Hook{Lessons: o.Lessons, Store: store, Connection: jiraConn, Done: []string{"shipped to prod"}}
	ctx := context.Background()
	checkIgnoredDeliveries(t, hook)
	noLesson := webhook("jira:issue_updated", "To Do", "Done", "Fix the footer", nil)
	if got, _ := hook.Receive(ctx, "t", noLesson); got.Ignored != tickets.IgnoredNotMomo {
		t.Errorf("an issue with no lesson gave %+v", got)
	}
	shipped := webhookOf(firstKey, "jira:issue_updated", "To Do", "Shipped to prod", "Fix the footer", nil)
	byKey, err := hook.Receive(ctx, "t", shipped)
	if err != nil || !byKey.Shipped || byKey.Lesson != lessonID {
		t.Errorf("a ticket matched by its key gave %+v %v", byKey, err)
	}
	if _, err := hook.Receive(ctx, "t", []byte("{")); err == nil {
		t.Error("a body that is not JSON was taken")
	}
}

// checkIgnoredDeliveries finds each delivery that is not a ship passed over without a ship, with its reason.
func checkIgnoredDeliveries(t *testing.T, hook tickets.Hook) {
	t.Helper()
	cases := map[string]struct {
		body []byte
		want string
	}{
		"not an update": {
			webhook("comment_created", "To Do", "Done", "x", nil), tickets.IgnoredNotATransition,
		},
		"no status item": {
			[]byte(`{"webhookEvent":"jira:issue_updated","changelog":{"items":[{"field":"assignee"}]}}`),
			tickets.IgnoredNotATransition,
		},
		"not done":     {webhook("jira:issue_updated", "To Do", "In Progress", "x", nil), tickets.IgnoredNotDone},
		"done to done": {webhook("jira:issue_updated", "Done", "Done", "x", nil), tickets.IgnoredNotDone},
		"an other ticket": {
			webhook("jira:issue_updated", "To Do", "Done", "Fix the footer", nil), "",
		},
	}
	for name, c := range cases {
		got, err := hook.Receive(context.Background(), "t", c.body)
		if err != nil || got.Shipped || (c.want != "" && got.Ignored != c.want) {
			t.Errorf("%s gave %+v %v", name, got, err)
		}
	}
}

// @obligation AC-79
// TestALabelAndTheStatusCategoryMatchADoneTicket covers the label match and a status the category marks done.
func TestALabelAndTheStatusCategoryMatchADoneTicket(t *testing.T) {
	o, store, _ := outbox(t, &jira{})
	hook := tickets.Hook{Lessons: o.Lessons, Store: store, Connection: jiraConn}
	labelled := webhook("jira:issue_updated", "Review", "Finished", "plain", []string{"x", lessonID})
	got, err := hook.Receive(context.Background(), "t", labelled)
	if err != nil || !got.Shipped || got.Lesson != lessonID {
		t.Errorf("a labelled ticket in a done category gave %+v %v", got, err)
	}
}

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
