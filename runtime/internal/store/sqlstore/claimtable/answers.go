package claimtable

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// SaveTicketAnswer inserts an answer unless one is kept for its run, path and attempt, and gives the one kept.
func (t *Table) SaveTicketAnswer(ctx context.Context, answer store.TicketAnswer) (store.TicketAnswer, bool, error) {
	doc, err := json.Marshal(answer.Payload)
	if err != nil {
		return store.TicketAnswer{}, false, failed("encoding a ticket answer", err)
	}
	saved := false
	err = t.d.Tx(ctx, true, func(tx *sql.Tx) error {
		done, err := tx.ExecContext(ctx, t.d.Q(`INSERT INTO ticket_answers (run_id, path, attempt, doc, received)
			VALUES (?, ?, ?, ?, ?) ON CONFLICT (run_id, path, attempt) DO NOTHING`),
			answer.RunID, answer.Path, answer.Attempt, string(doc), nanos(answer.At))
		if err != nil {
			return failed("saving a ticket answer", err)
		}
		changed, err := done.RowsAffected()
		saved = changed == 1
		return failed("saving a ticket answer", err)
	})
	if err != nil || saved {
		return answer, saved, err
	}
	kept, err := t.answers(ctx, `SELECT run_id, path, attempt, doc, received, delivered FROM ticket_answers
		WHERE run_id = ? AND path = ? AND attempt = ?`, answer.RunID, answer.Path, answer.Attempt)
	if err != nil || len(kept) == 0 {
		return store.TicketAnswer{}, false, err
	}
	return kept[0], false, nil
}

// TicketAnswers lists a run's ticket answers, oldest first.
func (t *Table) TicketAnswers(ctx context.Context, runID string) ([]store.TicketAnswer, error) {
	return t.answers(ctx, `SELECT run_id, path, attempt, doc, received, delivered FROM ticket_answers WHERE run_id = ?
		ORDER BY received, path, attempt`, runID)
}

func (t *Table) answers(ctx context.Context, query string, args ...any) ([]store.TicketAnswer, error) {
	rows, err := t.d.DB.QueryContext(ctx, t.d.Q(query), args...)
	if err != nil {
		return nil, failed("reading ticket answers", err)
	}
	defer func() { _ = rows.Close() }()
	found := []store.TicketAnswer{}
	for rows.Next() {
		var answer store.TicketAnswer
		var doc string
		var received, delivered int64
		if err := rows.Scan(&answer.RunID, &answer.Path, &answer.Attempt, &doc, &received, &delivered); err != nil {
			return nil, failed("reading a ticket answer", err)
		}
		if err := json.Unmarshal([]byte(doc), &answer.Payload); err != nil {
			return nil, failed("decoding a ticket answer", err)
		}
		answer.At, answer.Delivered = timeOf(received), delivered == 1
		found = append(found, answer)
	}
	return found, failed("reading ticket answers", rows.Err())
}
