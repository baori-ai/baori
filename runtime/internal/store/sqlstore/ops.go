package sqlstore

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// CreateOperation records a write's intent on disk before it is acknowledged. A later attempt of the same intent only
// moves the attempt on; anything else under that id is refused, as is a new attempt once an answer is recorded done.
func (s *Store) CreateOperation(op store.Operation) error {
	return s.tx(s.ctx(), true, func(tx *sql.Tx) error {
		existing, found, err := s.operation(tx, op.ID)
		if err != nil {
			return err
		}
		if !found {
			return s.putOperation(tx, op, true)
		}
		if existing.Digest != op.Digest || existing.RunID != op.RunID || existing.Path != op.Path {
			return fmt.Errorf("operation %s: %w", op.ID, store.ErrDigestChanged)
		}
		if existing.Status == store.OpDone {
			return &store.SettledOperation{Operation: existing}
		}
		existing.Attempt, existing.Status = op.Attempt, op.Status
		return s.putOperation(tx, existing, false)
	})
}

func (s *Store) operation(tx *sql.Tx, id string) (store.Operation, bool, error) {
	var op store.Operation
	var doc string
	err := tx.QueryRowContext(s.ctx(), s.q(`SELECT doc FROM operations WHERE id = ?`+s.d.ForUpdate), id).Scan(&doc)
	if errors.Is(err, sql.ErrNoRows) {
		return op, false, nil
	}
	if err != nil {
		return op, false, writeErr(err)
	}
	return op, true, decode(doc, &op)
}

func (s *Store) putOperation(tx *sql.Tx, op store.Operation, isNew bool) error {
	doc, err := encode(op)
	if err != nil {
		return err
	}
	query := `UPDATE operations SET status = ?, doc = ? WHERE run_id = ? AND id = ?`
	if isNew {
		query = `INSERT INTO operations (status, doc, run_id, id) VALUES (?, ?, ?, ?)`
	}
	_, err = tx.ExecContext(s.ctx(), s.q(query), op.Status, doc, op.RunID, op.ID)
	return writeErr(err)
}

// UpdateOperation moves an operation to a new status, on disk before it is acknowledged. Once done or failed, a further
// update is refused.
func (s *Store) UpdateOperation(id string, outcome store.Outcome) error {
	return s.tx(s.ctx(), true, func(tx *sql.Tx) error {
		op, found, err := s.operation(tx, id)
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("operation %s: %w", id, store.ErrNotFound)
		}
		if err := op.Take(outcome); err != nil {
			return err
		}
		return s.putOperation(tx, op, false)
	})
}

// Operation reads one operation whatever its status, with the answer it kept.
func (s *Store) Operation(id string) (store.Operation, error) {
	var op store.Operation
	var doc string
	err := s.db.QueryRowContext(s.ctx(), s.q(`SELECT doc FROM operations WHERE id = ?`), id).Scan(&doc)
	if errors.Is(err, sql.ErrNoRows) {
		return op, fmt.Errorf("operation %s: %w", id, store.ErrNotFound)
	}
	if err != nil {
		return op, fmt.Errorf("reading operation %s: %w", id, err)
	}
	return op, decode(doc, &op)
}

// Unresolved lists a run's operations that were sent and have no recorded answer.
func (s *Store) Unresolved(runID string) ([]store.Operation, error) {
	return s.operationsWhere(runID, `status IN (?, ?)`, store.OpSent, store.OpUnknown)
}

// Unanswered lists a run's operations that are done with no kept answer. The database leaves out each one with an
// answer, so no answer is read here.
func (s *Store) Unanswered(runID string) ([]store.Operation, error) {
	done, err := s.operationsWhere(runID, `status = ? AND `+s.d.Field("answer")+` = ''`, store.OpDone)
	return slices.DeleteFunc(done, func(op store.Operation) bool { return op.Answer != nil }), err
}

func (s *Store) operationsWhere(runID, where string, args ...any) ([]store.Operation, error) {
	rows, err := s.db.QueryContext(s.ctx(), s.q(`SELECT doc FROM operations WHERE run_id = ? AND `+where+` ORDER BY ord`),
		append([]any{runID}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("listing the operations of run %s: %w", runID, err)
	}
	defer func() { _ = rows.Close() }()
	found := []store.Operation{}
	for rows.Next() {
		var op store.Operation
		if err := scanDoc(rows, &op); err != nil {
			return nil, err
		}
		found = append(found, op)
	}
	return found, rows.Err()
}

// ClaimUnique gives a key to one operation, ever, on disk before it answers: the holder may claim it again, anyone else
// is told no.
func (s *Store) ClaimUnique(tool string, key []string, opID string) (bool, error) {
	claim, err := encode(append([]string{tool}, key...))
	if err != nil {
		return false, err
	}
	holder := ""
	err = s.tx(s.ctx(), true, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(s.ctx(), s.q(`INSERT INTO claims (claim, op_id) VALUES (?, ?)
			ON CONFLICT (claim) DO NOTHING`), claim, opID)
		if err != nil {
			return writeErr(err)
		}
		return writeErr(tx.QueryRowContext(s.ctx(), s.q(`SELECT op_id FROM claims WHERE claim = ?`), claim).Scan(&holder))
	})
	return holder == opID, err
}
