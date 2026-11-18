// Package claimtable keeps what keeps guard processes apart on one SQL store: a lease per scope and key, taken in one
// conditional upsert that overwrites only a lapsed lease or the holder's own, and the first answer of each slow tool
// ticket, kept by one insert that leaves an earlier answer as it was.
package claimtable

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrWrite marks a claim the database did not take.
var ErrWrite = errors.New("the claim could not be written")

// Steps is version 9 of every SQL store: the leases and the ticket answers.
func Steps(integer string) []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS leases (scope TEXT NOT NULL, lkey TEXT NOT NULL, holder TEXT NOT NULL,
			until_at ` + integer + ` NOT NULL, PRIMARY KEY (scope, lkey))`,
		`CREATE INDEX IF NOT EXISTS leases_until ON leases (until_at)`,
		`CREATE TABLE IF NOT EXISTS ticket_answers (run_id TEXT NOT NULL, path TEXT NOT NULL,
			attempt ` + integer + ` NOT NULL, doc TEXT NOT NULL, received ` + integer + ` NOT NULL,
			delivered ` + integer + ` NOT NULL DEFAULT 0, PRIMARY KEY (run_id, path, attempt))`,
		`CREATE INDEX IF NOT EXISTS ticket_answers_undelivered ON ticket_answers (delivered, run_id, path, attempt)`,
	}
}

// Dialect is what the store the tables live in gives them.
type Dialect struct {
	DB *sql.DB
	// Tx runs one transaction; a durable one is on disk before it returns.
	Tx func(ctx context.Context, durable bool, fn func(*sql.Tx) error) error
	// Q rewrites the ? placeholders for the engine.
	Q func(query string) string
}

// Table is the leases and ticket answers over one database.
type Table struct {
	d Dialect
}

// New gives the claims over the database the dialect names.
func New(d Dialect) *Table {
	return &Table{d: d}
}

func failed(what string, err error) error {
	if err != nil {
		return fmt.Errorf("%w: %s: %w", ErrWrite, what, err)
	}
	return nil
}

func nanos(at time.Time) int64 {
	return at.UnixNano()
}

func timeOf(n int64) time.Time {
	return time.Unix(0, n).UTC()
}

// Down takes version 9 away again.
func Down() []string {
	return []string{`DROP TABLE IF EXISTS ticket_answers`, `DROP TABLE IF EXISTS leases`}
}

// ErrHoldsAnswers marks a step down refused because ticket answers it would drop are still kept.
var ErrHoldsAnswers = errors.New("the store holds ticket answers")

// RefuseDown refuses to take version 9 away while any ticket answer is kept, since a run waiting on it would never
// get its answer; the backup taken before the migration is the way back then.
func RefuseDown(ctx context.Context, tx *sql.Tx, name string) error {
	var held int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM ticket_answers`).Scan(&held); err != nil {
		return fmt.Errorf("reading the ticket answers of %s: %w", name, err)
	}
	if held > 0 {
		return fmt.Errorf("%w: the store %s keeps %d ticket answers, and stepping it down would lose them, so it "+
			"is refused; restore the backup taken before the migration instead", ErrHoldsAnswers, name, held)
	}
	return nil
}
