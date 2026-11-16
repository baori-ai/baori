package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
)

// addIfMissing is the clause a step uses to add a column only when the table lacks it.
const addIfMissing = " ADD COLUMN IF NOT EXISTS "

// rerunnable gives the statement a step runs, so a step runs again over a schema that already holds it. Postgres
// adds a column only when it is missing by itself; SQLite has no such clause, so the store reads the table's columns
// and skips a statement whose column is there. Any other statement runs as written.
func (s *Store) rerunnable(ctx context.Context, tx *sql.Tx, statement string) (string, bool, error) {
	head, tail, found := strings.Cut(statement, addIfMissing)
	if !found || s.d.AddsColumnIfMissing {
		return statement, true, nil
	}
	table := strings.TrimSpace(strings.TrimPrefix(head, "ALTER TABLE"))
	column, _, _ := strings.Cut(strings.TrimSpace(tail), " ")
	columns, err := columnsOf(ctx, tx, table)
	if err != nil {
		return "", false, err
	}
	if slices.Contains(columns, column) {
		return "", false, nil
	}
	return head + " ADD COLUMN " + tail, true, nil
}

// columnsOf reads the names of a table's columns from a query that returns no rows.
func columnsOf(ctx context.Context, tx *sql.Tx, table string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT * FROM `+table+` WHERE 1 = 0`) //nolint:gosec // a table a shipped step names
	if err != nil {
		return nil, fmt.Errorf("reading the columns of %s: %w", table, err)
	}
	defer func() { _ = rows.Close() }()
	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("reading the columns of %s: %w", table, err)
	}
	return columns, nil
}
