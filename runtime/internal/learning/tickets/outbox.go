package tickets

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/brief"
)

// Store keeps the ticket rows; learntable.Tickets is one.
type Store interface {
	Save(ctx context.Context, tenant string, t learning.Ticket, at time.Time) error
	Get(ctx context.Context, tenant, lesson string) (learning.Ticket, bool, error)
	ByKey(ctx context.Context, tenant, connection, key string) (learning.Ticket, bool, error)
	MarkShipped(ctx context.Context, tenant, lesson string, at time.Time) (bool, error)
}

// ErrNotApproved marks a lesson that is not an approved agent change, so it makes no ticket.
var ErrNotApproved = errors.New("only an approved lesson that changes the agent makes a ticket")

// NoConnection is the reason given when the business set no ticket connection.
const NoConnection = "no ticket connection is set, so the brief is on the console to copy or download"

// Outbox sends the ticket of each approved agent change lesson: one per lesson, found before created, pending when it
// failed, and on the console when there is no ticket connection (Sender nil). It is a brief.Ticketer. It leaves no
// lesson.ticketed event: apply.Deps leaves the one, as it moves the lesson to applied.
type Outbox struct {
	Lessons learning.LessonStore
	Cases   learning.CaseStore
	Store   Store
	// Sender is the ticket connection; nil when config/learning.ts names none.
	Sender learning.TicketSender
	// Connection names the connection on a pending ticket; the console when there is no sender.
	Connection string
	Now        func() time.Time
}

var _ brief.Ticketer = Outbox{}

// Send sends a lesson's ticket again as often as asked: a ticket created or shipped is given back as it is, a pending
// one is tried again after the search for the lesson id, and a failure leaves it pending, the brief on the console.
func (o Outbox) Send(ctx context.Context, tenant, lesson string) (brief.Sent, error) {
	l, err := o.approved(ctx, tenant, lesson)
	if err != nil {
		return brief.Sent{}, err
	}
	held, has, err := o.Store.Get(ctx, tenant, lesson)
	if err != nil {
		return brief.Sent{}, err
	}
	if has && held.State != learning.TicketPending {
		return brief.Sent{Ticket: held}, nil
	}
	if o.Sender == nil {
		return o.pending(ctx, tenant, lesson, held, "console", NoConnection)
	}
	made, err := o.find(ctx, tenant, l)
	if err != nil {
		return o.pending(ctx, tenant, lesson, held, o.Connection, "the ticket could not be made yet: "+err.Error())
	}
	made.Attempts = held.Attempts + 1
	if err := o.Store.Save(ctx, tenant, made, o.now()); err != nil {
		return brief.Sent{}, err
	}
	return brief.Sent{Ticket: made}, nil
}

func (o Outbox) approved(ctx context.Context, tenant, lesson string) (learning.Lesson, error) {
	l, found, err := o.Lessons.Lesson(ctx, tenant, lesson)
	if err != nil {
		return learning.Lesson{}, fmt.Errorf("reading lesson %s: %w", lesson, err)
	}
	if !found || l.Path != learning.PathTicket || l.State != learning.StateApproved {
		return learning.Lesson{}, fmt.Errorf("%w: %s", ErrNotApproved, lesson)
	}
	return l, nil
}

func (o Outbox) find(ctx context.Context, tenant string, l learning.Lesson) (learning.Ticket, error) {
	existing, found, err := o.Sender.Find(ctx, l.ID)
	if err != nil {
		return learning.Ticket{}, err
	}
	if found {
		return existing, nil
	}
	b, err := brief.Make(ctx, o.Lessons, o.Cases, tenant, l.ID)
	if err != nil {
		return learning.Ticket{}, err
	}
	return o.Sender.Create(ctx, b)
}

func (o Outbox) pending(
	ctx context.Context, tenant, lesson string, held learning.Ticket, connection, reason string,
) (brief.Sent, error) {
	waiting := learning.Ticket{
		Lesson: lesson, Connection: connection, State: learning.TicketPending, Attempts: held.Attempts + 1,
	}
	if err := o.Store.Save(ctx, tenant, waiting, o.now()); err != nil {
		return brief.Sent{}, err
	}
	return brief.Sent{Ticket: waiting, Console: true, Reason: reason}, nil
}

func (o Outbox) now() time.Time {
	if o.Now == nil {
		return time.Now().UTC()
	}
	return o.Now()
}
