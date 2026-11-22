package tickets

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

var lessonID = regexp.MustCompile(`L-[0-9A-HJKMNP-TV-Z]{26}`)

// DefaultDone are the status names that mean an issue is done, compared without case.
func DefaultDone() []string {
	return []string{"done", "closed", "resolved", "completed", "released"}
}

// Received is what the webhook of a ticket change came to: the lesson it named, whether it marked that lesson shipped
// now, and when it did nothing, why.
type Received struct {
	Lesson  string
	Shipped bool
	Ignored string
}

// The reasons a delivery is ignored.
const (
	IgnoredNotATransition = "the delivery is not a status change"
	IgnoredNotDone        = "the status did not move to done, a reopen included"
	IgnoredNotMomo        = "the issue is not the ticket of a lesson"
	IgnoredAlready        = "the lesson was marked shipped already"
)

// Hook reads the signed webhook of the ticket connection, whose signature the guard checked before it got here, and
// marks a lesson shipped when its ticket reaches done. A repeat delivery and a reopen change nothing.
type Hook struct {
	Lessons    learning.LessonStore
	Store      Store
	Connection string
	// Done are the status names that mean done, DefaultDone when empty.
	Done []string
	Now  func() time.Time
}

type payload struct {
	Event string `json:"webhookEvent"`
	Issue struct {
		Key    string `json:"key"`
		Fields struct {
			Summary string   `json:"summary"`
			Labels  []string `json:"labels"`
			Status  struct {
				Name     string `json:"name"`
				Category struct {
					Key string `json:"key"`
				} `json:"statusCategory"`
			} `json:"status"`
		} `json:"fields"`
	} `json:"issue"`
	Changelog struct {
		Items []struct {
			Field string `json:"field"`
			From  string `json:"fromString"`
			To    string `json:"toString"`
		} `json:"items"`
	} `json:"changelog"`
}

// Receive handles one delivery. The lesson becomes shipped at most once: the move of its state is the one that counts,
// so a second delivery of the same done transition says it was marked already.
func (h Hook) Receive(ctx context.Context, tenant string, body []byte) (Received, error) {
	var p payload
	if err := json.Unmarshal(body, &p); err != nil {
		return Received{}, fmt.Errorf("the ticket webhook is not JSON: %w", err)
	}
	if ignored := h.ignored(p); ignored != "" {
		return Received{Ignored: ignored}, nil
	}
	lesson, err := h.lessonOf(ctx, tenant, p)
	if err != nil {
		return Received{}, err
	}
	if lesson == "" {
		return Received{Ignored: IgnoredNotMomo}, nil
	}
	first, err := h.ship(ctx, tenant, lesson)
	if err != nil {
		return Received{}, fmt.Errorf("marking lesson %s shipped: %w", lesson, err)
	}
	if _, err := h.Store.MarkShipped(ctx, tenant, lesson, h.now()); err != nil {
		return Received{}, err
	}
	if !first {
		return Received{Lesson: lesson, Ignored: IgnoredAlready}, nil
	}
	return Received{Lesson: lesson, Shipped: true}, nil
}

// ship moves a lesson to shipped from applied, where apply leaves a ticketed lesson, or from approved, where a ticket
// sent on its own leaves it, and says whether this move was the one.
func (h Hook) ship(ctx context.Context, tenant, lesson string) (bool, error) {
	for _, from := range []learning.State{learning.StateApplied, learning.StateApproved} {
		moved, err := h.Lessons.SetState(ctx, tenant, lesson, from, learning.StateShipped)
		if err != nil || moved {
			return moved, err
		}
	}
	return false, nil
}

func (h Hook) ignored(p payload) string {
	from, to, moved := statusMove(p)
	switch {
	case p.Event != "jira:issue_updated" || !moved:
		return IgnoredNotATransition
	case !h.done(to, p) || h.done(from, p):
		return IgnoredNotDone
	}
	return ""
}

func statusMove(p payload) (from, to string, found bool) {
	for _, item := range p.Changelog.Items {
		if item.Field == "status" {
			return item.From, item.To, true
		}
	}
	return "", "", false
}

func (h Hook) done(status string, p payload) bool {
	names := h.Done
	if len(names) == 0 {
		names = DefaultDone()
	}
	lowered := strings.ToLower(strings.TrimSpace(status))
	if slices.Contains(names, lowered) {
		return true
	}
	now := p.Issue.Fields.Status
	return lowered != "" && lowered == strings.ToLower(now.Name) && now.Category.Key == "done"
}

func (h Hook) lessonOf(ctx context.Context, tenant string, p payload) (string, error) {
	for _, label := range p.Issue.Fields.Labels {
		if found := lessonID.FindString(label); found != "" {
			return found, nil
		}
	}
	if found := lessonID.FindString(p.Issue.Fields.Summary); found != "" {
		return found, nil
	}
	ticket, found, err := h.Store.ByKey(ctx, tenant, h.Connection, p.Issue.Key)
	if err != nil || !found {
		return "", err
	}
	return ticket.Lesson, nil
}

func (h Hook) now() time.Time {
	if h.Now == nil {
		return time.Now().UTC()
	}
	return h.Now()
}
