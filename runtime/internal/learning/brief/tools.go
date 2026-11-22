package brief

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/builtin"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/health"
)

// Agent is the only agent the brief, ticket, answer and report tools are offered to.
const Agent = "momo"

// Sent is what sending a lesson's ticket came to: the ticket, and when it is not created yet, the brief for the
// console to show and why.
type Sent struct {
	Ticket  learning.Ticket
	Console bool
	Reason  string
}

// Ticketer sends the one ticket of a lesson.
type Ticketer interface {
	Send(ctx context.Context, tenant, lesson string) (Sent, error)
}

// Reporter makes the weekly report, keeping it, and gives the newest kept.
type Reporter interface {
	Make(ctx context.Context, tenant string, now time.Time) (health.Weekly, error)
	Latest(ctx context.Context, tenant string) (health.Weekly, bool, error)
}

// Deps is what the tools and the routes of this package stand on.
type Deps struct {
	Lessons learning.LessonStore
	Cases   learning.CaseStore
	Answers Answerer
	Tickets Ticketer
	Reports Reporter
	Now     func() time.Time
	// Tenant names the tenant of a console request; the default tenant when nil.
	Tenant func(r *http.Request) string
}

const (
	lessonKey   = "lesson"
	lessonInput = `{"type":"object","required":["lesson"],"additionalProperties":false,` +
		`"properties":{"lesson":{"type":"string","pattern":"^L-[0-9A-HJKMNP-TV-Z]{26}$"}}}`
	noInput = `{"type":"object","additionalProperties":false,"properties":{}}`
	open    = `{"type":"object"}`
)

type lessonCall struct {
	Lesson string `json:"lesson"`
}

// Register adds lessons.brief and report.weekly (read) and lessons.ticket and lessons.answered (write), offered to
// Momo alone.
func Register(r *builtin.Registry, d Deps) error {
	tools := []builtin.Tool{
		{
			Name: "lessons.brief", Access: builtin.AccessRead, Description: "Makes the brief of an agent change lesson.",
			Input: json.RawMessage(lessonInput), Run: d.briefTool,
		},
		{
			Name: "lessons.ticket", Access: builtin.AccessWrite, Description: "Sends the one ticket of an agent change lesson.",
			Input: json.RawMessage(lessonInput), Run: d.ticketTool,
		},
		{
			Name: "lessons.answered", Access: builtin.AccessWrite, Description: "Settles a lesson from its approval.",
			Input: json.RawMessage(lessonInput), Run: d.answeredTool,
		},
		{
			Name: "report.weekly", Access: builtin.AccessRead, Description: "Makes and keeps the weekly health report.",
			Input: json.RawMessage(noInput), Run: d.reportTool,
		},
	}
	for _, tool := range tools {
		tool.Agents, tool.Output = []string{Agent}, json.RawMessage(open)
		if err := r.Register(tool); err != nil {
			return fmt.Errorf("registering %s: %w", tool.Name, err)
		}
	}
	return nil
}

func (d Deps) now() time.Time {
	if d.Now == nil {
		return time.Now().UTC()
	}
	return d.Now()
}

func lessonOf(input json.RawMessage) (string, error) {
	var call lessonCall
	if err := json.Unmarshal(input, &call); err != nil || call.Lesson == "" {
		return "", fmt.Errorf("the input names no lesson: %w", errNoLessonInput)
	}
	return call.Lesson, nil
}

func (d Deps) briefTool(ctx context.Context, c builtin.Caller, input json.RawMessage) (any, error) {
	id, err := lessonOf(input)
	if err != nil {
		return nil, err
	}
	b, err := d.briefOf(ctx, c.Tenant, id)
	if err != nil {
		return nil, err
	}
	record, err := Document(b)
	if err != nil {
		return nil, err
	}
	ticket := Jira(b)
	return map[string]any{
		lessonKey: id, "record": json.RawMessage(record), "ticket": map[string]string{
			"summary": ticket.Summary, "description": ticket.Description,
		}, "markdown": ClaudeCode(b),
	}, nil
}

func (d Deps) ticketTool(ctx context.Context, c builtin.Caller, input json.RawMessage) (any, error) {
	id, err := lessonOf(input)
	if err != nil {
		return nil, err
	}
	sent, err := d.Tickets.Send(ctx, c.Tenant, id)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		lessonKey: id, "state": sent.Ticket.State, "connection": sent.Ticket.Connection, "key": sent.Ticket.Key,
		"url": sent.Ticket.URL, "console": sent.Console, "reason": sent.Reason,
	}, nil
}

func (d Deps) answeredTool(ctx context.Context, c builtin.Caller, input json.RawMessage) (any, error) {
	id, err := lessonOf(input)
	if err != nil {
		return nil, err
	}
	state, err := d.Answers.Settle(ctx, c.Tenant, id, d.now())
	if err != nil {
		return nil, err
	}
	return map[string]any{lessonKey: id, "state": state}, nil
}

func (d Deps) reportTool(ctx context.Context, c builtin.Caller, _ json.RawMessage) (any, error) {
	return d.Reports.Make(ctx, c.Tenant, d.now())
}
