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
