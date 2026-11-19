package sqlstore

import (
	"database/sql"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// EraseContent removes the content of a run and keeps its outline, then compacts, so the erased bytes are gone from
// the store before erase is reported done.
func (s *Store) EraseContent(runID string) error {
	err := s.tx(s.ctx(), true, func(tx *sql.Tx) error {
		if err := s.eraseRun(tx, runID); err != nil {
			return err
		}
		if err := s.rewrite(tx, `steps`, `path`, runID, eraseStep); err != nil {
			return err
		}
		if err := s.rewrite(tx, `operations`, `id`, runID, eraseOperation); err != nil {
			return err
		}
		return s.rewrite(tx, `events`, `seq`, runID, eraseEvent)
	})
	if err != nil {
		return err
	}
	return s.compact()
}

func (s *Store) compact() error {
	if s.d.Compact == nil {
		return nil
	}
	if err := s.d.Compact(s.ctx(), s.db); err != nil {
		return fmt.Errorf("compacting %s after an erase: %w", s.name, err)
	}
	return nil
}

func (s *Store) eraseRun(tx *sql.Tx, runID string) error {
	var doc string
	err := tx.QueryRowContext(s.ctx(), s.q(`SELECT doc FROM runs WHERE id = ?`+s.d.ForUpdate), runID).Scan(&doc)
	if err != nil {
		return notFound("run", runID, err)
	}
	var run store.Run
	if err := decode(doc, &run); err != nil {
		return err
	}
	store.EraseRun(&run)
	if doc, err = encode(run); err != nil {
		return err
	}
	_, err = tx.ExecContext(s.ctx(), s.q(`UPDATE runs SET doc = ? WHERE id = ?`), doc, runID)
	return writeErr(err)
}

func eraseStep(doc string) (string, error) {
	var step store.StepResult
	if err := decode(doc, &step); err != nil {
		return "", err
	}
	store.EraseStep(&step)
	return encode(step)
}

func eraseOperation(doc string) (string, error) {
	var op store.Operation
	if err := decode(doc, &op); err != nil {
		return "", err
	}
	store.EraseOperation(&op)
	return encode(op)
}

func eraseEvent(doc string) (string, error) {
	var e store.Event
	if err := decode(doc, &e); err != nil {
		return "", err
	}
	store.EraseEvent(&e)
	return encode(e)
}

// rewrite runs every record of a run in one table through fn and writes the result back. The table and column names
// are this package's own constants, never input.
func (s *Store) rewrite(tx *sql.Tx, table, column, runID string, fn func(string) (string, error)) error {
	rows, err := tx.QueryContext(s.ctx(), s.q(`SELECT `+column+`, doc FROM `+table+` WHERE run_id = ?`), runID)
	if err != nil {
		return writeErr(err)
	}
	changed, err := readAll(rows, fn)
	if err != nil {
		return err
	}
	for at, doc := range changed {
		query := `UPDATE ` + table + ` SET doc = ? WHERE run_id = ? AND CAST(` + column + ` AS TEXT) = ?`
		if _, err := tx.ExecContext(s.ctx(), s.q(query), doc, runID, at); err != nil {
			return writeErr(err)
		}
	}
	return nil
}

// readAll runs every row through fn. A read that stops part way is an error, so a partial set is never written back
// (RL-5b7b). rows.Err reports any read failure, so the deferred Close after a full read has nothing left to report.
func readAll(rows *sql.Rows, fn func(string) (string, error)) (map[string]string, error) {
	defer func() { _ = rows.Close() }()
	changed := map[string]string{}
	for rows.Next() {
		var at, doc string
		if err := rows.Scan(&at, &doc); err != nil {
			return nil, writeErr(err)
		}
		var err error
		if changed[at], err = fn(doc); err != nil {
			return nil, err
		}
	}
	if err := rows.Err(); err != nil {
		return nil, writeErr(err)
	}
	return changed, nil
}
