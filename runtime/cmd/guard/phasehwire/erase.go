package phasehwire

import (
	"context"
	"database/sql"
)

// querier is a database or a transaction a query runs on.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func appendStrings(rows *sql.Rows, into []string) ([]string, error) {
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		into = append(into, value)
	}
	return into, rows.Err()
}

// eraser runs the deletes of one erasure in a transaction, counting the rows it removed and keeping the first error.
type eraser struct {
	ctx     context.Context
	tx      *sql.Tx
	q       func(string) string
	tenant  string
	removed int
	err     error
}

func (e *eraser) run(query string, args ...any) {
	if e.err != nil {
		return
	}
	done, err := e.tx.ExecContext(e.ctx, e.q(query), append([]any{e.tenant}, args...)...)
	if err != nil {
		e.err = err
		return
	}
	count, err := done.RowsAffected()
	e.removed += int(count)
	e.err = err
}

// forgetThing forgets a thing, its keys, links and flags, and every happening that touched it with its touches.
func (e *eraser) forgetThing(thing string) {
	if e.err != nil {
		return
	}
	rows, err := e.tx.QueryContext(e.ctx, e.q(`SELECT happening FROM brain_touches WHERE tenant = ? AND thing = ?`),
		e.tenant, thing)
	if err != nil {
		e.err = err
		return
	}
	happenings, err := appendStrings(rows, nil)
	if err != nil {
		e.err = err
		return
	}
	for _, happening := range happenings {
		e.run(`DELETE FROM brain_touches WHERE tenant = ? AND happening = ?`, happening)
		e.run(`DELETE FROM brain_happenings WHERE tenant = ? AND id = ?`, happening)
	}
	e.run(`DELETE FROM brain_keys WHERE tenant = ? AND thing = ?`, thing)
	e.run(`DELETE FROM brain_links WHERE tenant = ? AND (from_thing = ? OR to_thing = ?)`, thing, thing)
	e.run(`DELETE FROM brain_flags WHERE tenant = ? AND thing = ?`, thing)
	e.run(`DELETE FROM brain_things WHERE tenant = ? AND id = ?`, thing)
}
