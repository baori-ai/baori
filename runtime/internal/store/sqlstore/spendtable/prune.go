package spendtable

import (
	"context"
	"database/sql"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// keptMonths is how many calendar months the month spend keeps.
const keptMonths = 12

// pruneBatch bounds one delete, so pruning never holds a long lock.
const pruneBatch = 500

// Prune deletes the months older than the last twelve, in bounded batches.
func (t *Table) Prune(ctx context.Context, now time.Time) error {
	at := now.UTC()
	oldest := store.MonthOf(time.Date(at.Year(), at.Month()-keptMonths+1, 1, 0, 0, 0, 0, time.UTC))
	for _, statement := range []string{
		`DELETE FROM spend_calls WHERE (agent, month, call) IN
			(SELECT agent, month, call FROM spend_calls WHERE month < ? LIMIT ?)`,
		`DELETE FROM spend_months WHERE (agent, month) IN
			(SELECT agent, month FROM spend_months WHERE month < ? LIMIT ?)`,
	} {
		if err := t.sweep(ctx, statement, oldest); err != nil {
			return err
		}
	}
	return nil
}

func (t *Table) sweep(ctx context.Context, statement, oldest string) error {
	for {
		var deleted int64
		err := t.d.Tx(ctx, false, func(tx *sql.Tx) error {
			result, err := tx.ExecContext(ctx, t.d.Q(statement), oldest, pruneBatch)
			if err == nil {
				deleted, err = result.RowsAffected()
			}
			return failed(err)
		})
		if err != nil || deleted < pruneBatch {
			return err
		}
	}
}
