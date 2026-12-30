package sqlstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/claimtable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/runsearch"
)

func (s *Store) ctx() context.Context {
	return context.Background()
}

// CreateRun records a new run under its tenant, the default tenant when it names none; of two under one id exactly
// one is kept.
func (s *Store) CreateRun(run store.Run) error {
	run.Tenant = tenantOf(run.Tenant)
	doc, err := s.encodeRun(run)
	if err != nil {
		return err
	}
	insert, args := s.insertRun(run, doc)
	return s.tx(s.ctx(), false, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(s.ctx(), s.q(insert), args...)
		return created(result, err, "run", run.ID)
	})
}

// insertRun is the statement that stores a new run in the columns this schema version has. Its agent is set here, not
// by its first event, so a run that appends none, as a knowledge sync, is found by a search from the start.
func (s *Store) insertRun(run store.Run, doc string) (string, []any) {
	columns := []string{"id", "status", "created", "doc", "plan"}
	args := []any{run.ID, run.Status, nanos(run.Created), doc, string(run.Plan)}
	if s.Current() >= searchVersion {
		columns, args = append(columns, "agent", "filled"), append(args, run.Agent, 1)
	}
	if s.Current() >= learningVersion {
		columns, args = append(columns, "tenant"), append(args, run.Tenant)
	}
	return `INSERT INTO runs (` + strings.Join(columns, ", ") + `) VALUES (?` +
		strings.Repeat(", ?", len(columns)-1) + `) ON CONFLICT (id) DO NOTHING`, args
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

// UpdateRun replaces a run's record. The tenant it was created under and what it started on stay. A run as it was
// loaded carries both, so it is written with no read before it; any other takes them from its record first.
func (s *Store) UpdateRun(run store.Run) error {
	return s.tx(s.ctx(), false, func(tx *sql.Tx) error {
		if run.Tenant != "" {
			err := s.replaceRun(tx, run, ` AND `+runsearch.Recorded(s.d.Field(releaseField))+` = ?`, run.ReleaseDigest)
			if !errors.Is(err, store.ErrNotFound) {
				return err
			}
		}
		if err := s.keptCreation(tx, &run); err != nil {
			return err
		}
		return s.replaceRun(tx, run, "")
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
		run, err := s.runOf(doc, plan)
		if err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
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
		if err != nil {
			return writeErr(err)
		}
		return claimtable.Delivered(s.ctx(), tx, s.q, runID, saved)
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
	run, err := s.runOf(doc, plan)
	if err != nil {
		return store.Run{}, nil, err
	}
	steps, err := s.stepsOf(runID)
	return run, steps, err
}

// Step returns one step result of a run by its path, read by its key alone.
func (s *Store) Step(runID, path string) (store.StepResult, error) {
	var doc string
	err := s.db.QueryRowContext(s.ctx(), s.q(`SELECT doc FROM steps WHERE run_id = ? AND path = ?`), runID, path).
		Scan(&doc)
	if err != nil {
		return store.StepResult{}, notFound("step "+path+" of run", runID, err)
	}
	var step store.StepResult
	if err := decode(doc, &step); err != nil {
		return store.StepResult{}, err
	}
	return store.CloneStep(step), nil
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

// InputSealer seals a run's input before it is stored and opens it when the run is read, bound to the run's id.
type InputSealer interface {
	SealValue(value any, context []byte) (string, error)
	OpenValue(text string, context []byte) (any, error)
}

// ErrSealedInput marks a stored run input this guard cannot open: it holds no key, or not the key it was sealed with.
var ErrSealedInput = errors.New("the stored run input does not open")

// runDoc is a run as its row keeps it: the input sealed beside the rest, never in clear once a sealer is set.
type runDoc struct {
	store.Run
	Sealed string `json:"sealedInput,omitempty"`
}

// SealInputs seals the input of every run written from now on. A run written before keeps its input as it was
// written until its next write, and is read as it is.
func (s *Store) SealInputs(sealer InputSealer) {
	s.sealer = sealer
}

func inputContext(runID string) []byte {
	return []byte("baori run input\x00" + runID)
}

func (s *Store) encodeRun(run store.Run) (string, error) {
	if s.sealer == nil || run.Input == nil {
		return encode(run)
	}
	sealed, err := s.sealer.SealValue(run.Input, inputContext(run.ID))
	if err != nil {
		return "", fmt.Errorf("%w: sealing the input of run %s: %w", ErrWrite, run.ID, err)
	}
	run.Input = nil
	return encode(runDoc{Run: run, Sealed: sealed})
}

func (s *Store) runOf(doc, plan string) (store.Run, error) {
	var found runDoc
	if err := decode(doc, &found); err != nil {
		return found.Run, err
	}
	run := found.Run
	run.Tenant = tenantOf(run.Tenant)
	if plan != "" {
		run.Plan = json.RawMessage(plan)
	}
	if found.Sealed == "" {
		return run, nil
	}
	if s.sealer == nil {
		return run, fmt.Errorf("%w: run %s was sealed under a key this guard does not hold", ErrSealedInput, run.ID)
	}
	input, err := s.sealer.OpenValue(found.Sealed, inputContext(run.ID))
	if err != nil {
		return run, fmt.Errorf("%w: run %s was sealed under another key; restore the key it was written with",
			ErrSealedInput, run.ID)
	}
	run.Input = input
	return run, nil
}

func (s *Store) searchDB() runsearch.DB {
	return runsearch.DB{Query: s.db, Rewrite: s.q, Actor: s.d.Field("actor")}
}

// SearchRuns gives one page of the matching runs from the runs columns, newest first, marked filling while runs
// stored before version 6 are still waiting for the background fill.
func (s *Store) SearchRuns(q store.RunQuery) (store.RunPage, error) {
	page, err := s.searchDB().Page(s.ctx(), q)
	if err != nil {
		return page, err
	}
	left, err := s.searchDB().Unfilled(s.ctx(), 1)
	page.Filling = len(left) > 0
	return page, err
}

// RunCodes lists the error codes the runs ended with, with their counts.
func (s *Store) RunCodes(agents []string) ([]store.CodeCount, error) {
	return s.searchDB().CodeCounts(s.ctx(), agents)
}

// FillRuns fills the search columns of up to batch runs stored before version 6, each in its own short transaction
// that holds the run's row from reading the run and its stored events to writing the fill, so a usage appended
// meanwhile waits and then adds to the filled cost. It says how many it took. Zero means none is left. A run that
// cannot be read is marked filled with what is known, so one broken run never stops the fill.
func (s *Store) FillRuns(ctx context.Context, batch int) (int, error) {
	ids, err := s.searchDB().Unfilled(ctx, batch)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := s.tx(ctx, false, func(tx *sql.Tx) error { return s.fillRun(ctx, tx, id) }); err != nil {
			return 0, err
		}
	}
	return len(ids), nil
}

func (s *Store) fillRun(ctx context.Context, tx *sql.Tx, id string) error {
	var doc, plan string
	err := tx.QueryRowContext(ctx, s.q(`SELECT doc, plan FROM runs WHERE id = ? AND filled = 0`+s.d.ForUpdate), id).
		Scan(&doc, &plan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return writeErr(err)
	}
	run, err := s.runOf(doc, plan)
	if err != nil {
		run = store.Run{}
	}
	stored, _ := s.eventsIn(ctx, tx, id)
	if s.fillHook != nil {
		s.fillHook(id)
	}
	row := store.Summarise(run, stored)
	row.ID = id
	fill := runsearch.Fill(row)
	_, err = tx.ExecContext(ctx, s.q(fill.SQL), fill.Args...)
	return writeErr(err)
}

func (s *Store) eventsIn(ctx context.Context, tx *sql.Tx, runID string) ([]store.Event, error) {
	rows, err := tx.QueryContext(ctx, s.q(`SELECT doc FROM events WHERE run_id = ? ORDER BY seq`), runID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	found := []store.Event{}
	for rows.Next() {
		var e store.Event
		if err := scanDoc(rows, &e); err != nil {
			return nil, err
		}
		found = append(found, e)
	}
	return found, rows.Err()
}
