package claimtable

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// errRaced is a hold another writer took the same attempt of at the same moment; the sender retries later.
var errRaced = errors.New("another early answer was held at the same moment")

// HoldAnswer keeps an early answer at the attempt after the last one held under its run and path, in one transaction:
// the same payload held there already is a repeat and writes nothing, and most answers not yet delivered refuse it.
func (t *Table) HoldAnswer(ctx context.Context, answer store.TicketAnswer, most int) (bool, error) {
	doc, err := json.Marshal(answer.Payload)
	if err != nil {
		return false, failed("encoding an early answer", err)
	}
	held := false
	err = t.d.Tx(ctx, true, func(tx *sql.Tx) error {
		next, waiting, repeat, err := t.heldAt(ctx, tx, answer, string(doc))
		if err != nil || repeat {
			return err
		}
		if waiting >= most {
			return store.ErrHeldFull
		}
		done, err := tx.ExecContext(ctx, t.d.Q(`INSERT INTO ticket_answers (run_id, path, attempt, doc, received)
			VALUES (?, ?, ?, ?, ?) ON CONFLICT (run_id, path, attempt) DO NOTHING`),
			answer.RunID, answer.Path, next, string(doc), nanos(answer.At))
		if err != nil {
			return failed("holding an early answer", err)
		}
		if changed, err := done.RowsAffected(); err != nil || changed != 1 {
			return failed("holding an early answer", errors.Join(err, errRaced))
		}
		held = true
		return nil
	})
	return held, err
}

// heldAt reads the answers held under a run and path: the attempt the next one takes, how many wait undelivered, and
// whether the same payload is held already.
func (t *Table) heldAt(ctx context.Context, tx *sql.Tx, answer store.TicketAnswer, doc string) (int, int, bool, error) {
	rows, err := tx.QueryContext(ctx, t.d.Q(`SELECT attempt, doc, delivered FROM ticket_answers
		WHERE run_id = ? AND path = ?`), answer.RunID, answer.Path)
	if err != nil {
		return 0, 0, false, failed("reading the early answers held", err)
	}
	defer func() { _ = rows.Close() }()
	last, waiting := 0, 0
	for rows.Next() {
		var attempt int
		var seen string
		var delivered int64
		if err := rows.Scan(&attempt, &seen, &delivered); err != nil {
			return 0, 0, false, failed("reading an early answer held", err)
		}
		if seen == doc {
			return 0, 0, true, nil
		}
		last, waiting = max(last, attempt), waiting+int(1-delivered)
	}
	return last + 1, waiting, false, failed("reading the early answers held", rows.Err())
}

// ForgetHeld deletes a fixed batch of the held answers under a path prefix whose run ended or is gone, oldest
// received first, read through the received index.
func (t *Table) ForgetHeld(ctx context.Context, prefix string, limit int) (int, error) {
	done, err := t.d.DB.ExecContext(ctx, t.d.Q(`DELETE FROM ticket_answers WHERE (run_id, path, attempt) IN (
		SELECT a.run_id, a.path, a.attempt FROM ticket_answers a LEFT JOIN runs r ON r.id = a.run_id
		WHERE a.path LIKE ? AND (r.id IS NULL OR r.status IN (?, ?, ?, ?)) ORDER BY a.received LIMIT ?)`),
		prefix+"%", store.RunCompleted, store.RunStopped, store.RunFailed, store.RunSkipped, limit)
	if err != nil {
		return 0, failed("forgetting the early answers of ended runs", err)
	}
	gone, err := done.RowsAffected()
	return int(gone), failed("forgetting the early answers of ended runs", err)
}
