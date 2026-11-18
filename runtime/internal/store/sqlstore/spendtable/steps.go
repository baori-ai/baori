// Package spendtable keeps the month spend in the run database: one row per agent and UTC calendar month with its
// settled money in whole nanos, its tokens, started steps and run time, and one row per model call with its
// reservation. Every write is one durable transaction under the month row's lock, so guards in many processes share
// one month budget.
package spendtable

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Steps is version 8 of every SQL store: the month rows and the call rows of the month spend.
func Steps(integer string) []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS spend_months (agent TEXT NOT NULL, month TEXT NOT NULL,
			nanos ` + integer + ` NOT NULL, currency TEXT NOT NULL, tokens_in ` + integer + ` NOT NULL,
			tokens_out ` + integer + ` NOT NULL, cache_write ` + integer + ` NOT NULL,
			cache_read ` + integer + ` NOT NULL, counted ` + integer + ` NOT NULL, steps ` + integer + ` NOT NULL,
			millis ` + integer + ` NOT NULL, PRIMARY KEY (agent, month))`,
		`CREATE TABLE IF NOT EXISTS spend_calls (agent TEXT NOT NULL, month TEXT NOT NULL, call TEXT NOT NULL,
			open ` + integer + ` NOT NULL, doc TEXT NOT NULL, PRIMARY KEY (agent, month, call))`,
		`CREATE INDEX IF NOT EXISTS spend_calls_call ON spend_calls (agent, call)`,
	}
}

// Down takes version 8 away again.
func Down() []string {
	return []string{`DROP TABLE IF EXISTS spend_calls`, `DROP TABLE IF EXISTS spend_months`}
}

// ErrHoldsSpend marks a step down refused because the month spend it would drop is still kept.
var ErrHoldsSpend = errors.New("the store holds month spend")

// RefuseDown refuses to take version 8 away while any month spend is kept, since that would reset every month
// budget to zero.
func RefuseDown(ctx context.Context, tx *sql.Tx, name string) error {
	var held int
	err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM spend_months`).Scan(&held)
	if err != nil {
		return fmt.Errorf("reading the month spend of %s: %w", name, err)
	}
	if held > 0 {
		return fmt.Errorf("%w: the store %s keeps the month spend of %d agent months, and stepping it down would "+
			"reset every month budget to zero, so it is refused; run this guard or a newer one on it",
			ErrHoldsSpend, name, held)
	}
	return nil
}
