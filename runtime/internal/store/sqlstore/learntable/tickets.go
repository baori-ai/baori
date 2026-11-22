package learntable

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

// Tickets keeps the one ticket of each agent change lesson in learning_tickets, by tenant and lesson.
type Tickets struct {
	D Dialect
}

// Save keeps a lesson's ticket, replacing the row of the same lesson unless it is shipped already: a shipped ticket
// never goes back.
func (t Tickets) Save(ctx context.Context, tenant string, k learning.Ticket, at time.Time) error {
	err := t.D.Tx(ctx, true, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, t.D.Q(`INSERT INTO learning_tickets
			(tenant, lesson, connection, ticket_key, url, state, attempts, at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (tenant, lesson) DO UPDATE SET connection = excluded.connection,
			ticket_key = excluded.ticket_key, url = excluded.url, state = excluded.state,
			attempts = excluded.attempts, at = excluded.at WHERE learning_tickets.state <> 'shipped'`),
			tenant, k.Lesson, k.Connection, nullable(k.Key), nullable(k.URL), k.State, k.Attempts, at.UnixNano())
		return err
	})
	if err != nil {
		return fmt.Errorf("keeping the ticket of lesson %s: %w", k.Lesson, err)
	}
	return nil
}

// Get gives a lesson's ticket, and false when it has none.
func (t Tickets) Get(ctx context.Context, tenant, lesson string) (learning.Ticket, bool, error) {
	return t.one(ctx, `WHERE tenant = ? AND lesson = ?`, tenant, lesson)
}

// ByKey gives the ticket a connection's issue key belongs to, and false when none does.
func (t Tickets) ByKey(ctx context.Context, tenant, connection, key string) (learning.Ticket, bool, error) {
	return t.one(ctx, `WHERE tenant = ? AND connection = ? AND ticket_key = ?`, tenant, connection, key)
}

func (t Tickets) one(ctx context.Context, where string, args ...any) (learning.Ticket, bool, error) {
	var found learning.Ticket
	var key, url sql.NullString
	err := t.D.DB.QueryRowContext(ctx, t.D.Q(`SELECT lesson, connection, ticket_key, url, state, attempts
		FROM learning_tickets `+where), args...).Scan(
		&found.Lesson, &found.Connection, &key, &url, &found.State, &found.Attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return learning.Ticket{}, false, nil
	}
	if err != nil {
		return learning.Ticket{}, false, fmt.Errorf("reading a ticket: %w", err)
	}
	found.Key, found.URL = key.String, url.String
	return found, true, nil
}

// MarkShipped moves a created ticket to shipped and says whether it moved: only the first call on a created ticket
// does, so a second delivery of the same done transition changes nothing.
func (t Tickets) MarkShipped(ctx context.Context, tenant, lesson string, at time.Time) (bool, error) {
	var moved int64
	err := t.D.Tx(ctx, true, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, t.D.Q(`UPDATE learning_tickets SET state = 'shipped', shipped_at = ?
			WHERE tenant = ? AND lesson = ? AND state = 'created'`), at.UnixNano(), tenant, lesson)
		if err == nil {
			moved, err = result.RowsAffected()
		}
		return err
	})
	if err != nil {
		return false, fmt.Errorf("marking the ticket of lesson %s shipped: %w", lesson, err)
	}
	return moved == 1, nil
}

func nullable(text string) any {
	if text == "" {
		return nil
	}
	return text
}
