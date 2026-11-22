// Package tickets sends the one ticket of an agent change lesson through the business's own ticket connection, and
// reads the signed webhook that says it shipped. The lesson id travels with the ticket in its summary (and a label when
// the connection's create tool takes one), a search for that id comes before every create so a retry never opens a
// second ticket, and when no ticket can be made the brief is shown on the console and the ticket stays pending.
package tickets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/brief"
)

// Caller makes a connector tool call for the guard, fenced and audited; the guard's connector caller is one.
type Caller interface {
	Call(ctx context.Context, tool connections.Tool, input any) (any, error)
}

// Toolbox finds a compiled connector tool by its grant name, <connection>/<tool>; connections.Tools is one.
type Toolbox interface {
	Find(name string) (connections.Tool, bool)
}

// ErrToolMissing marks a ticket connection whose compiled tools lack the one the sender needs.
var ErrToolMissing = errors.New("the ticket connection has no such tool compiled")

// ErrNoAnswer marks a ticket tool whose answer holds no issue.
var ErrNoAnswer = errors.New("the ticket connection answered with no issue")

// Sender is a learning.TicketSender over a Jira connection's pinned tools.
type Sender struct {
	Connection string
	Tools      Toolbox
	Caller     Caller
	CloudID    string
	Project    string
	IssueType  string
	// Site is the web address issues open at, without a trailing slash; empty takes it from the answer to a create.
	Site string
	// CreateTool and SearchTool are the pinned names of the two tools, createJiraIssue and searchJiraIssuesUsingJql
	// when empty.
	CreateTool string
	SearchTool string
	// Tell leaves the connector.called value of each call on Momo's run.
	Tell func(value map[string]any)
}

var _ learning.TicketSender = Sender{}

// Find searches the connection for an issue that carries the lesson id.
func (s Sender) Find(ctx context.Context, lesson string) (learning.Ticket, bool, error) {
	jql := fmt.Sprintf(`labels = %q OR summary ~ "\"%s\""`, lesson, lesson)
	answer, err := s.call(ctx, orDefault(s.SearchTool, "searchJiraIssuesUsingJql"), "read", map[string]any{
		"cloudId": s.CloudID, "jql": jql, "maxResults": 1,
	})
	if err != nil {
		return learning.Ticket{}, false, err
	}
	issues, _ := answer["issues"].([]any)
	if len(issues) == 0 {
		return learning.Ticket{}, false, nil
	}
	first, _ := issues[0].(map[string]any)
	key, _ := first["key"].(string)
	if key == "" {
		return learning.Ticket{}, false, fmt.Errorf("%w: the search found an issue with no key", ErrNoAnswer)
	}
	return s.ticketOf(lesson, key, ""), true, nil
}

// Create opens the ticket of a brief: the summary and description rendered from it, the lesson id in the summary and,
// when the create tool takes labels, as a label.
func (s Sender) Create(ctx context.Context, b learning.Brief) (learning.Ticket, error) {
	name := orDefault(s.CreateTool, "createJiraIssue")
	tool, err := s.tool(name)
	if err != nil {
		return learning.Ticket{}, err
	}
	ticket := brief.Jira(b)
	input := map[string]any{
		"cloudId": s.CloudID, "projectKey": s.Project, "issueTypeName": orDefault(s.IssueType, "Task"),
		"summary": ticket.Summary, "description": ticket.Description,
	}
	if declares(tool, "labels") {
		input["labels"] = []string{b.Lesson}
	}
	answer, err := s.send(ctx, tool, "write", input)
	if err != nil {
		return learning.Ticket{}, err
	}
	key, _ := answer["key"].(string)
	if key == "" {
		return learning.Ticket{}, fmt.Errorf("%w: the create gave no key", ErrNoAnswer)
	}
	self, _ := answer["self"].(string)
	return s.ticketOf(b.Lesson, key, self), nil
}

func (s Sender) ticketOf(lesson, key, self string) learning.Ticket {
	return learning.Ticket{
		Lesson: lesson, Connection: s.Connection, Key: key, URL: s.address(key, self), State: learning.TicketCreated,
	}
}

func (s Sender) address(key, self string) string {
	if s.Site != "" {
		return s.Site + "/browse/" + key
	}
	parsed, err := url.Parse(self)
	if err != nil || parsed.Host == "" {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host + "/browse/" + key
}

func (s Sender) tool(name string) (connections.Tool, error) {
	tool, found := s.Tools.Find(s.Connection + "/" + name)
	if !found {
		return connections.Tool{}, fmt.Errorf("%w: %s/%s", ErrToolMissing, s.Connection, name)
	}
	return tool, nil
}

func (s Sender) call(ctx context.Context, name, access string, input map[string]any) (map[string]any, error) {
	tool, err := s.tool(name)
	if err != nil {
		return nil, err
	}
	return s.send(ctx, tool, access, input)
}

func (s Sender) send(
	ctx context.Context, tool connections.Tool, access string, input map[string]any,
) (map[string]any, error) {
	output, err := s.Caller.Call(ctx, tool, input)
	outcome := "executed"
	if err != nil {
		outcome = "failed"
	}
	if s.Tell != nil {
		value := map[string]any{
			"connection": s.Connection, "tool": s.Connection + "/" + tool.Name, "access": access, "outcome": outcome,
		}
		if tool.Hash != "" {
			value["hash"] = tool.Hash
		}
		s.Tell(value)
	}
	if err != nil {
		return nil, fmt.Errorf("calling %s/%s: %w", s.Connection, tool.Name, err)
	}
	return answerOf(output)
}

func answerOf(output any) (map[string]any, error) {
	if held, ok := output.(map[string]any); ok {
		if text, isText := held["text"].(string); isText && len(held) == 1 {
			return answerOf(text)
		}
		return held, nil
	}
	var raw []byte
	switch held := output.(type) {
	case string:
		raw = []byte(held)
	case []byte:
		raw = held
	case json.RawMessage:
		raw = held
	default:
		return nil, fmt.Errorf("%w: %T", ErrNoAnswer, output)
	}
	var read map[string]any
	if err := json.Unmarshal(raw, &read); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoAnswer, err)
	}
	return read, nil
}

func declares(tool connections.Tool, property string) bool {
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if json.Unmarshal(tool.Input, &schema) != nil {
		return false
	}
	_, found := schema.Properties[property]
	return found
}

func orDefault(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
