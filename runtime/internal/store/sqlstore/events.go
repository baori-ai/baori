package sqlstore

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/claimtable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/controltable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/runsearch"
)

// AppendEvent gives an event the next seq of its run and records it. The run's row is held while the seq is taken, so
// two appends never share one; the unique (run, seq) key refuses it if they did.
func (s *Store) AppendEvent(runID string, e store.Event) (int, error) {
	seq := 0
	err := s.tx(s.ctx(), false, func(tx *sql.Tx) error {
		if err := s.lockRun(tx, runID); err != nil {
			return err
		}
		err := tx.QueryRowContext(s.ctx(), s.q(`SELECT COALESCE(MAX(seq), 0) + 1 FROM events WHERE run_id = ?`), runID).
			Scan(&seq)
		if err != nil {
			return writeErr(err)
		}
		saved := e
		saved.Seq = seq
		doc, err := encode(saved)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(s.ctx(), s.q(`INSERT INTO events (run_id, seq, doc) VALUES (?, ?, ?)`), runID, seq, doc)
		changes := runsearch.Changes(runID, e)
		if err == nil && store.IsUsage(e) {
			changes, err = s.unlessCounted(tx, runID, e, changes)
		}
		for _, change := range changes {
			if err == nil {
				_, err = tx.ExecContext(s.ctx(), s.q(change.SQL), change.Args...)
			}
		}
		return writeErr(err)
	})
	if err != nil {
		return 0, err
	}
	return seq, nil
}

// Events returns a run's events from a seq on, that seq included, in seq order.
func (s *Store) Events(runID string, from int) ([]store.Event, error) {
	if _, _, err := s.exists(runID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(s.ctx(), s.q(`SELECT doc FROM events WHERE run_id = ? AND seq >= ? ORDER BY seq`),
		runID, from)
	if err != nil {
		return nil, fmt.Errorf("reading the events of run %s: %w", runID, err)
	}
	defer func() { _ = rows.Close() }()
	found := []store.Event{}
	for rows.Next() {
		var e store.Event
		if err := scanDoc(rows, &e); err != nil {
			return nil, err
		}
		e.Timestamp.Time = e.Timestamp.UTC()
		found = append(found, e)
	}
	return found, rows.Err()
}

func (s *Store) exists(runID string) (string, string, error) {
	var doc, plan string
	err := s.db.QueryRowContext(s.ctx(), s.q(`SELECT doc, plan FROM runs WHERE id = ?`), runID).Scan(&doc, &plan)
	if err != nil {
		return "", "", notFound("run", runID, err)
	}
	return doc, plan, nil
}

// unlessCounted drops the cost change of a usage the run already holds, so a usage written twice is counted once.
func (s *Store) unlessCounted(tx *sql.Tx, runID string, e store.Event, changes []runsearch.Change) (
	[]runsearch.Change, error,
) {
	rows, err := tx.QueryContext(s.ctx(), s.q(`SELECT doc FROM events WHERE run_id = ? AND doc LIKE ?`), runID,
		`%"`+events.NameModelAttempt+`"%`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	key, held := store.UsageKey(e), 0
	for rows.Next() {
		var stored store.Event
		if scanDoc(rows, &stored) == nil && store.UsageKey(stored) == key {
			held++
		}
	}
	if held > 1 {
		changes = nil
	}
	return changes, rows.Err()
}

func (s *Store) claims() *claimtable.Table {
	return claimtable.New(claimtable.Dialect{DB: s.db, Tx: s.tx, Q: s.q})
}

// TakeLease takes a lease that is free, lapsed or the holder's own, in one conditional upsert.
func (s *Store) TakeLease(lease store.Lease, now time.Time) (store.Lease, bool, error) {
	return s.claims().TakeLease(s.ctx(), lease, now)
}

// FreeLease drops a lease while the holder given holds it.
func (s *Store) FreeLease(scope, key, holder string) (bool, error) {
	return s.claims().FreeLease(s.ctx(), scope, key, holder)
}

// HeldLease reads a live lease.
func (s *Store) HeldLease(scope, key string, now time.Time) (store.Lease, bool, error) {
	return s.claims().HeldLease(s.ctx(), scope, key, now)
}

// SaveTicketAnswer keeps the first answer of a run, path and attempt.
func (s *Store) SaveTicketAnswer(answer store.TicketAnswer) (store.TicketAnswer, bool, error) {
	return s.claims().SaveTicketAnswer(s.ctx(), answer)
}

// TicketAnswers lists a run's ticket answers, oldest first.
func (s *Store) TicketAnswers(runID string) ([]store.TicketAnswer, error) {
	return s.claims().TicketAnswers(s.ctx(), runID)
}

// LapsedRuns lists a page of the runs of a status whose run lease lapsed or that hold none.
func (s *Store) LapsedRuns(status string, now time.Time, after int64, limit int) ([]string, int64, error) {
	return s.claims().LapsedRuns(s.ctx(), status, now, after, limit)
}

// UndeliveredAnswers lists a page of the ticket answers not yet delivered to waiting runs.
func (s *Store) UndeliveredAnswers(after store.TicketAnswer, limit int) ([]store.TicketAnswer, error) {
	return s.claims().UndeliveredAnswers(s.ctx(), after, limit)
}

// HoldAnswer keeps an early answer at the next attempt under its run and path, unless it repeats one held there.
func (s *Store) HoldAnswer(answer store.TicketAnswer, most int) (bool, error) {
	return s.claims().HoldAnswer(s.ctx(), answer, most)
}

// ForgetHeld deletes a batch of the held answers under a path prefix whose run ended or is gone.
func (s *Store) ForgetHeld(prefix string, limit int) (int, error) {
	return s.claims().ForgetHeld(s.ctx(), prefix, limit)
}

func (s *Store) controls() *controltable.Table {
	return controltable.New(controltable.Dialect{DB: s.db, Tx: s.tx, Q: s.q})
}

// Control reads the control state in force by its one key.
func (s *Store) Control() (store.ControlState, error) {
	return s.controls().Control(s.ctx())
}

// SetControl writes the next control state and its record in one transaction, only from the revision before it.
func (s *Store) SetControl(next store.ControlState, record store.ControlRecord) (store.ControlState, error) {
	return s.controls().SetControl(s.ctx(), next, record)
}

// RecordControl appends a record of controls.
func (s *Store) RecordControl(record store.ControlRecord) error {
	return s.controls().RecordControl(s.ctx(), record)
}

// ControlRecords lists the newest records of controls, newest first.
func (s *Store) ControlRecords(limit int) ([]store.ControlRecord, error) {
	return s.controls().ControlRecords(s.ctx(), limit)
}
