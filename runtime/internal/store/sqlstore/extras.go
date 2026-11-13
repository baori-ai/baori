package sqlstore

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// sweepBatch bounds how many expired repeat records one read forgets, by the expiry index.
const sweepBatch = 100

func isWrite(err error) bool {
	return errors.Is(err, ErrWrite)
}

// SaveOutbox appends a message to the outbox.
func (s *Store) SaveOutbox(message store.Message) error {
	doc, err := encode(message)
	if err != nil {
		return err
	}
	return s.tx(s.ctx(), false, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(s.ctx(), s.q(`INSERT INTO outbox (doc) VALUES (?)`), doc)
		return writeErr(err)
	})
}

// Outbox returns every message, oldest first.
func (s *Store) Outbox() ([]store.Message, error) {
	found := []store.Message{}
	err := s.each(`SELECT doc FROM outbox ORDER BY ord`, nil, func(rows *sql.Rows) error {
		var message store.Message
		err := scanDoc(rows, &message)
		found = append(found, message)
		return err
	})
	return found, err
}

func (s *Store) each(query string, args []any, fn func(*sql.Rows) error) error {
	rows, err := s.db.QueryContext(s.ctx(), s.q(query), args...)
	if err != nil {
		return fmt.Errorf("reading the store: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := fn(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// SaveCard records a card, or replaces the record of the same approval, connection and revision.
func (s *Store) SaveCard(card store.Card) error {
	doc, err := encode(card)
	if err != nil {
		return err
	}
	return s.tx(s.ctx(), false, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(s.ctx(), s.q(`INSERT INTO cards (approval_id, connection, revision, doc) VALUES (?, ?, ?, ?)
			ON CONFLICT (approval_id, connection, revision) DO UPDATE SET doc = excluded.doc`),
			card.ApprovalID, card.Connection, card.Revision, doc)
		return writeErr(err)
	})
}

// Cards lists the cards of an approval, oldest first.
func (s *Store) Cards(approvalID string) ([]store.Card, error) {
	found := []store.Card{}
	query := `SELECT doc FROM cards WHERE approval_id = ? ORDER BY ord`
	err := s.each(query, []any{approvalID}, func(rows *sql.Rows) error {
		var card store.Card
		err := scanDoc(rows, &card)
		found = append(found, card)
		return err
	})
	return found, err
}

// Repeat reads the record of a repeat key within its window, after forgetting a bounded batch of expired records.
func (s *Store) Repeat(scope, key string, now time.Time) (store.Repeat, bool, error) {
	err := s.tx(s.ctx(), false, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(s.ctx(), s.q(`DELETE FROM repeats WHERE ord IN
			(SELECT ord FROM repeats WHERE expires <= ? ORDER BY expires LIMIT ?)`), nanos(now), sweepBatch)
		return writeErr(err)
	})
	if err != nil {
		return store.Repeat{}, false, err
	}
	held := store.Repeat{Scope: scope, Key: key}
	var expires int64
	err = s.db.QueryRowContext(s.ctx(), s.q(`SELECT digest, run_id, expires FROM repeats WHERE scope = ? AND rkey = ?`),
		scope, key).Scan(&held.Digest, &held.RunID, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return store.Repeat{}, false, nil
	}
	if err != nil {
		return store.Repeat{}, false, fmt.Errorf("reading a repeat key: %w", err)
	}
	held.Expires = timeOf(expires)
	return held, now.Before(held.Expires), nil
}

// SaveRepeat remembers a repeat record, on disk before it is acknowledged, so a replay after a restart is deduped.
func (s *Store) SaveRepeat(record store.Repeat) error {
	return s.tx(s.ctx(), true, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(s.ctx(), s.q(`INSERT INTO repeats (scope, rkey, digest, run_id, expires)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (scope, rkey) DO UPDATE SET digest = excluded.digest, run_id = excluded.run_id,
			expires = excluded.expires`), record.Scope, record.Key, record.Digest, record.RunID, nanos(record.Expires))
		return writeErr(err)
	})
}

// TagSubject records that a run touched a subject, once.
func (s *Store) TagSubject(runID, subject string) error {
	return s.tx(s.ctx(), false, func(tx *sql.Tx) error {
		if err := s.lockRun(tx, runID); err != nil {
			return err
		}
		_, err := tx.ExecContext(s.ctx(), s.q(`INSERT INTO subjects (subject, run_id) VALUES (?, ?)
			ON CONFLICT (subject, run_id) DO NOTHING`), subject, runID)
		return writeErr(err)
	})
}

// RunsAbout lists the runs tagged with a subject, oldest first.
func (s *Store) RunsAbout(subject string) ([]store.Run, error) {
	return s.runsOf(s.q(`SELECT r.doc, r.plan FROM runs r JOIN subjects t ON t.run_id = r.id WHERE t.subject = ?
		ORDER BY r.ord`), subject)
}
