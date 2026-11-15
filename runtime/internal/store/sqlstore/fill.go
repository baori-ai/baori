package sqlstore

import (
	"context"
	"database/sql"
	"errors"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/runsearch"
)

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
