package claimtable

import (
	"context"
	"database/sql"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// LapsedRuns lists a page of the runs of a status whose run lease lapsed or that hold none, by the runs_status and
// leases keys, after the position given. It gives the position of the last run listed.
func (t *Table) LapsedRuns(ctx context.Context, status string, now time.Time, after int64, limit int) (
	[]string, int64, error,
) {
	rows, err := t.d.DB.QueryContext(ctx, t.d.Q(`SELECT r.ord, r.id FROM runs r LEFT JOIN leases l
		ON l.scope = ? AND l.lkey = r.id WHERE r.status = ? AND r.ord > ? AND (l.until_at IS NULL OR l.until_at <= ?)
		ORDER BY r.ord LIMIT ?`), store.LeaseRun, status, after, nanos(now), limit)
	if err != nil {
		return nil, after, failed("listing the runs whose lease lapsed", err)
	}
	defer func() { _ = rows.Close() }()
	found := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&after, &id); err != nil {
			return nil, after, failed("reading a run whose lease lapsed", err)
		}
		found = append(found, id)
	}
	return found, after, failed("listing the runs whose lease lapsed", rows.Err())
}

// UndeliveredAnswers lists a page of the ticket answers not yet delivered to waiting runs, after the answer given.
func (t *Table) UndeliveredAnswers(ctx context.Context, after store.TicketAnswer, limit int) (
	[]store.TicketAnswer, error,
) {
	return t.answers(ctx, `SELECT a.run_id, a.path, a.attempt, a.doc, a.received, a.delivered FROM ticket_answers a
		JOIN runs r ON r.id = a.run_id WHERE a.delivered = 0 AND r.status = ?
		AND (a.run_id, a.path, a.attempt) > (?, ?, ?) ORDER BY a.run_id, a.path, a.attempt LIMIT ?`,
		store.RunWaiting, after.RunID, after.Path, after.Attempt, limit)
}

// Delivered marks the kept answer of a step attempt delivered, inside the transaction that saves the step's result,
// once that result no longer waits, and the held early answer the step took.
func Delivered(ctx context.Context, tx *sql.Tx, q func(string) string, runID string, res store.StepResult) error {
	if res.Status == events.StatusWaiting {
		return nil
	}
	marks := []store.Took{{Path: res.Path, Attempt: res.Attempt}}
	if res.Took != nil {
		marks = append(marks, *res.Took)
	}
	for _, mark := range marks {
		_, err := tx.ExecContext(ctx, q(`UPDATE ticket_answers SET delivered = 1 WHERE run_id = ? AND path = ?
			AND attempt = ? AND delivered = 0`), runID, mark.Path, mark.Attempt)
		if err != nil {
			return failed("marking a ticket answer delivered", err)
		}
	}
	return nil
}
