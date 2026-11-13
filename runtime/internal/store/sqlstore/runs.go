package sqlstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/store"
)

func (s *Store) ctx() context.Context {
	return context.Background()
}

// CreateRun records a new run; of two under one id exactly one is kept.
func (s *Store) CreateRun(run store.Run) error {
	doc, err := encode(run)
	if err != nil {
		return err
	}
	return s.tx(s.ctx(), false, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(s.ctx(), s.q(`INSERT INTO runs (id, status, created, doc, plan) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (id) DO NOTHING`), run.ID, run.Status, nanos(run.Created), doc, string(run.Plan))
		return created(result, err, "run", run.ID)
	})
}

func created(result sql.Result, err error, kind, id string) error {
	if err != nil {
		return fmt.Errorf("%w: %s %s: %w", ErrWrite, kind, id, err)
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return fmt.Errorf("%s %s: %w", kind, id, store.ErrExists)
	}
	return nil
}

func changed(result sql.Result, err error, kind, id string) error {
	if err != nil {
		return fmt.Errorf("%w: %s %s: %w", ErrWrite, kind, id, err)
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return fmt.Errorf("%s %s: %w", kind, id, store.ErrNotFound)
	}
	return nil
}

// UpdateRun replaces a run's record.
func (s *Store) UpdateRun(run store.Run) error {
	doc, err := encode(run)
	if err != nil {
		return err
	}
	return s.tx(s.ctx(), false, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(s.ctx(), s.q(`UPDATE runs SET status = ?, doc = ?, plan = ? WHERE id = ?`),
			run.Status, doc, string(run.Plan), run.ID)
		return changed(result, err, "run", run.ID)
	})
}

// Runs lists the runs with a status by the status index, oldest first; an empty status lists them all.
func (s *Store) Runs(status string) ([]store.Run, error) {
	query, args := `SELECT doc, plan FROM runs ORDER BY ord`, []any{}
	if status != "" {
		query, args = `SELECT doc, plan FROM runs WHERE status = ? ORDER BY ord`, []any{status}
	}
	return s.runsOf(s.q(query), args...)
}

func (s *Store) runsOf(query string, args ...any) ([]store.Run, error) {
	rows, err := s.db.QueryContext(s.ctx(), query, args...)
	if err != nil {
		return nil, fmt.Errorf("listing runs: %w", err)
	}
	defer func() { _ = rows.Close() }()
	runs := []store.Run{}
	for rows.Next() {
		var doc, plan string
		if err := rows.Scan(&doc, &plan); err != nil {
			return nil, fmt.Errorf("listing runs: %w", err)
		}
		run, err := runOf(doc, plan)
		if err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

func runOf(doc, plan string) (store.Run, error) {
	var run store.Run
	if err := decode(doc, &run); err != nil {
		return run, err
	}
	if plan != "" {
		run.Plan = json.RawMessage(plan)
	}
	return run, nil
}

// SaveStep records a step's latest result at its path.
func (s *Store) SaveStep(runID, path string, r store.StepResult) error {
	saved := r
	saved.Path = path
	doc, err := encode(saved)
	if err != nil {
		return err
	}
	return s.tx(s.ctx(), false, func(tx *sql.Tx) error {
		if err := s.lockRun(tx, runID); err != nil {
			return err
		}
		_, err := tx.ExecContext(s.ctx(), s.q(`INSERT INTO steps (run_id, path, doc) VALUES (?, ?, ?)
			ON CONFLICT (run_id, path) DO UPDATE SET doc = excluded.doc`), runID, path, doc)
		return writeErr(err)
	})
}

func writeErr(err error) error {
	if err != nil {
		return fmt.Errorf("%w: %w", ErrWrite, err)
	}
	return nil
}

// lockRun holds a run's row for the rest of the transaction, or says it is not found.
func (s *Store) lockRun(tx *sql.Tx, runID string) error {
	var id string
	err := tx.QueryRowContext(s.ctx(), s.q(`SELECT id FROM runs WHERE id = ?`+s.d.ForUpdate), runID).Scan(&id)
	if err != nil {
		return notFound("run", runID, err)
	}
	return nil
}

// LoadRun returns a run and its step results, in the order they were first saved.
func (s *Store) LoadRun(runID string) (store.Run, []store.StepResult, error) {
	doc, plan, err := s.exists(runID)
	if err != nil {
		return store.Run{}, nil, err
	}
	run, err := runOf(doc, plan)
	if err != nil {
		return store.Run{}, nil, err
	}
	steps, err := s.stepsOf(runID)
	return run, steps, err
}

func (s *Store) stepsOf(runID string) ([]store.StepResult, error) {
	rows, err := s.db.QueryContext(s.ctx(), s.q(`SELECT doc FROM steps WHERE run_id = ? ORDER BY ord`), runID)
	if err != nil {
		return nil, fmt.Errorf("reading the steps of run %s: %w", runID, err)
	}
	defer func() { _ = rows.Close() }()
	steps := []store.StepResult{}
	for rows.Next() {
		var step store.StepResult
		if err := scanDoc(rows, &step); err != nil {
			return nil, err
		}
		steps = append(steps, store.CloneStep(step))
	}
	return steps, rows.Err()
}

func scanDoc(rows *sql.Rows, into any) error {
	var doc string
	if err := rows.Scan(&doc); err != nil {
		return fmt.Errorf("reading a record: %w", err)
	}
	return decode(doc, into)
}
