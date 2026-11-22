package learntable

// The weekly numbers and scan cursors of learning.LessonStore over learning_numbers and learning_cursors, and the one
// grouped read the fleet review ranks agents from: a sum per agent over a window of weeks, never one query per agent.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

func partialFlag(on bool) int {
	if on {
		return 1
	}
	return 0
}

// SaveNumbers keeps an agent's weekly row, replacing the row of the same week.
func (s *Lessons) SaveNumbers(ctx context.Context, tenant string, n learning.Numbers) error {
	signals, err := json.Marshal(n.Signals)
	if err != nil {
		return fmt.Errorf("writing the signals of %s: %w", n.Agent, err)
	}
	return s.d.Tx(ctx, true, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, s.d.Q(`INSERT INTO learning_numbers (tenant, agent, week, runs, succeeded,
			cost_micros, guard_passed, signals, partial) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (tenant, agent, week) DO UPDATE SET runs = excluded.runs, succeeded = excluded.succeeded,
			cost_micros = excluded.cost_micros, guard_passed = excluded.guard_passed, signals = excluded.signals,
			partial = excluded.partial`), tenant, n.Agent, n.Week, n.Runs, n.Succeeded, n.CostMicros, n.GuardPassed,
			string(signals), partialFlag(n.Partial))
		if err != nil {
			return fmt.Errorf("keeping the numbers of %s for %s: %w", n.Agent, n.Week, err)
		}
		return nil
	})
}

func readNumbers(rows *sql.Rows, agent string, withAgent bool) (learning.Numbers, error) {
	n := learning.Numbers{Agent: agent}
	var signals string
	var partial int
	dest := []any{&n.Week, &n.Runs, &n.Succeeded, &n.CostMicros, &n.GuardPassed, &signals, &partial}
	if withAgent {
		dest = append([]any{&n.Agent}, dest...)
	}
	if err := rows.Scan(dest...); err != nil {
		return n, fmt.Errorf("reading a weekly row of %s: %w", n.Agent, err)
	}
	if err := json.Unmarshal([]byte(signals), &n.Signals); err != nil {
		return n, fmt.Errorf("reading the signals of %s: %w", n.Agent, err)
	}
	n.Partial = partial != 0
	return n, nil
}

const numberColumns = `week, runs, succeeded, cost_micros, guard_passed, signals, partial`

// Numbers gives an agent's last weekly rows, newest first, at most weeks.
func (s *Lessons) Numbers(ctx context.Context, tenant, agent string, weeks int) ([]learning.Numbers, error) {
	rows, err := s.d.DB.QueryContext(ctx, s.d.Q(`SELECT `+numberColumns+` FROM learning_numbers
		WHERE tenant = ? AND agent = ? ORDER BY week DESC LIMIT ?`), tenant, agent, weeks)
	if err != nil {
		return nil, fmt.Errorf("reading the weekly numbers of %s: %w", agent, err)
	}
	defer func() { _ = rows.Close() }()
	found := []learning.Numbers{}
	for rows.Next() {
		n, err := readNumbers(rows, agent, false)
		if err != nil {
			return nil, err
		}
		found = append(found, n)
	}
	return found, rows.Err()
}

// Fleet gives the weekly rows of every agent from fromWeek on, by agent and then newest week first, in one query
// whatever the number of agents; the fleet review groups them.
func (s *Lessons) Fleet(ctx context.Context, tenant, fromWeek string) ([]learning.Numbers, error) {
	rows, err := s.d.DB.QueryContext(ctx, s.d.Q(`SELECT agent, `+numberColumns+` FROM learning_numbers
		WHERE tenant = ? AND week >= ? ORDER BY agent, week DESC`), tenant, fromWeek)
	if err != nil {
		return nil, fmt.Errorf("reading the fleet's numbers: %w", err)
	}
	defer func() { _ = rows.Close() }()
	fleet := []learning.Numbers{}
	for rows.Next() {
		n, err := readNumbers(rows, "", true)
		if err != nil {
			return nil, err
		}
		fleet = append(fleet, n)
	}
	return fleet, rows.Err()
}

// OpenLessons gives every open lesson of every agent, oldest first, in one query.
func (s *Lessons) OpenLessons(ctx context.Context, tenant string) ([]learning.Lesson, error) {
	rows, err := s.d.DB.QueryContext(ctx, s.d.Q(`SELECT `+lessonColumns+` FROM learning_lessons
		WHERE tenant = ? AND state IN (`+openList()+`) ORDER BY created, id`), tenant)
	if err != nil {
		return nil, fmt.Errorf("listing the open lessons: %w", err)
	}
	return readLessons(rows)
}

// Cursor gives where an agent's last scan stopped; an empty cursor and a zero time when none ran.
func (s *Lessons) Cursor(ctx context.Context, tenant, agent string) (string, time.Time, error) {
	var cursor string
	var since int64
	err := s.d.DB.QueryRowContext(ctx, s.d.Q(`SELECT cursor, since FROM learning_cursors WHERE tenant = ? AND agent = ?`),
		tenant, agent).Scan(&cursor, &since)
	if errors.Is(err, sql.ErrNoRows) {
		return "", time.Time{}, nil
	}
	if err != nil {
		return "", time.Time{}, fmt.Errorf("reading the scan cursor of %s: %w", agent, err)
	}
	return cursor, lessonMoment(since), nil
}

// SaveCursor keeps where an agent's scan stopped and the time it has read from.
func (s *Lessons) SaveCursor(ctx context.Context, tenant, agent, cursor string, since time.Time) error {
	return s.d.Tx(ctx, true, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, s.d.Q(`INSERT INTO learning_cursors (tenant, agent, cursor, since) VALUES (?, ?, ?, ?)
			ON CONFLICT (tenant, agent) DO UPDATE SET cursor = excluded.cursor, since = excluded.since`),
			tenant, agent, cursor, lessonNanos(since))
		if err != nil {
			return fmt.Errorf("keeping the scan cursor of %s: %w", agent, err)
		}
		return nil
	})
}
