package learntable

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

// Settled is a lesson that reached its state in a week: whose agent, which state and the measure it expected.
type Settled struct {
	Lesson  string
	Agent   string
	State   learning.State
	Expects learning.Measure
}

// Ledger reads the lessons that moved in a span of time, for the weekly health report.
type Ledger struct {
	D Dialect
}

// Settled gives the lessons of a tenant last updated from a time up to, not including, another, oldest first.
func (l Ledger) Settled(ctx context.Context, tenant string, from, to time.Time) ([]Settled, error) {
	rows, err := l.D.DB.QueryContext(ctx, l.D.Q(`SELECT id, agent, state, expects FROM learning_lessons
		WHERE tenant = ? AND updated >= ? AND updated < ? ORDER BY updated, id`),
		tenant, from.UnixNano(), to.UnixNano())
	if err != nil {
		return nil, fmt.Errorf("reading the lessons of a week: %w", err)
	}
	defer func() { _ = rows.Close() }()
	found := []Settled{}
	for rows.Next() {
		var s Settled
		if err := rows.Scan(&s.Lesson, &s.Agent, &s.State, &s.Expects); err != nil {
			return nil, fmt.Errorf("reading a lesson of a week: %w", err)
		}
		found = append(found, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading the lessons of a week: %w", err)
	}
	return found, nil
}

// reportPrefix names the learning_cursors rows that hold weekly reports. An agent name cannot hold a colon, so no
// scan cursor can share a name with a report.
const reportPrefix = "report:"

// Reports keeps each week's health report as a document in learning_cursors under the name report:<week>, since the
// version 14 schema has no table of its own for them and no step may be added.
type Reports struct {
	D Dialect
}

// Save keeps the report of a week, replacing the one of the same week.
func (r Reports) Save(ctx context.Context, tenant, week string, document []byte) error {
	err := r.D.Tx(ctx, true, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, r.D.Q(`INSERT INTO learning_cursors (tenant, agent, cursor, since)
			VALUES (?, ?, ?, 0) ON CONFLICT (tenant, agent) DO UPDATE SET cursor = excluded.cursor`),
			tenant, reportPrefix+week, string(document))
		return err
	})
	if err != nil {
		return fmt.Errorf("keeping the report of %s: %w", week, err)
	}
	return nil
}

// Latest gives the report of the newest week kept, and false when none was.
func (r Reports) Latest(ctx context.Context, tenant string) ([]byte, bool, error) {
	var document string
	err := r.D.DB.QueryRowContext(ctx, r.D.Q(`SELECT cursor FROM learning_cursors
		WHERE tenant = ? AND agent LIKE ? ORDER BY agent DESC LIMIT 1`), tenant, reportPrefix+"%").Scan(&document)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("reading the newest report: %w", err)
	}
	return []byte(document), true, nil
}
