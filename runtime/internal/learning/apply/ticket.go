package apply

import (
	"context"
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/rewrite"
)

// TitleLength is the most characters of a lesson's text a ticket's title takes.
const TitleLength = 80

// The acceptance lines every agent change ticket carries.
const (
	AcceptExposing = "The cases that exposed the lesson give the better answer."
	AcceptKept     = "The kept good cases give the same answer as before."
)

// BriefOf makes the brief of an agent change lesson with its cases attached as ready test cases.
func BriefOf(l learning.Lesson, cases []learning.Case) learning.Brief {
	title := strings.TrimSpace(strings.SplitN(l.Text, "\n", 2)[0])
	if runes := []rune(title); len(runes) > TitleLength {
		title = string(runes[:TitleLength])
	}
	return learning.Brief{
		Lesson: l.ID, Agent: l.Agent, AgentVersion: l.AgentVersion, Title: title, Change: l.Text,
		Why: l.Evidence.Rationale, Evidence: l.Evidence, Cases: cases, Acceptance: []string{AcceptExposing, AcceptKept},
	}
}

func (r *run) ticket(ctx context.Context, approved []answered) {
	for _, a := range approved {
		ticket, err := r.send(ctx, a.lesson)
		if err != nil {
			r.result.Failed = append(r.result.Failed, rewrite.Unplaced{Lesson: a.lesson.ID, Error: err.Error()})
			continue
		}
		r.result.Tickets = append(r.result.Tickets, Ticketed{
			Lesson: a.lesson.ID, Key: ticket.Key, URL: ticket.URL, State: ticket.State,
		})
		moved, err := r.d.Lessons.SetState(ctx, r.req.Tenant, a.lesson.ID, learning.StateApproved, learning.StateApplied)
		r.keep(err, "marking lesson %s ticketed", a.lesson.ID)
		if moved && ticket.Key != "" {
			r.emit(ctx, events.Custom(events.NameLessonTicketed, map[string]any{
				fieldLesson: a.lesson.ID, "ticket": ticket.Key,
			}), a.lesson.ID)
		}
	}
}

// send finds the lesson's one ticket, or creates it with the cases attached.
func (r *run) send(ctx context.Context, l learning.Lesson) (learning.Ticket, error) {
	found, held, err := r.d.Tickets.Find(ctx, l.ID)
	if err != nil {
		return learning.Ticket{}, fmt.Errorf("looking for the ticket of lesson %s: %w", l.ID, err)
	}
	if held {
		return found, nil
	}
	cases, err := r.d.Replay.Attach(ctx, r.req.Tenant, l)
	if err != nil {
		return learning.Ticket{}, fmt.Errorf("attaching the cases of lesson %s: %w", l.ID, err)
	}
	created, err := r.d.Tickets.Create(ctx, BriefOf(l, cases))
	if err != nil {
		return learning.Ticket{}, fmt.Errorf("creating the ticket of lesson %s: %w", l.ID, err)
	}
	return created, nil
}
