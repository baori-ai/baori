package sqlstore

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/approval"
)

// CreateApproval records a new approval at its first revision.
func (s *Store) CreateApproval(given store.Approval) error {
	saved := approval.Opened(given)
	doc, err := encode(saved)
	if err != nil {
		return err
	}
	return s.tx(s.ctx(), true, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(s.ctx(), s.q(`INSERT INTO approvals (id, run_id, status, expires, doc)
			VALUES (?, ?, ?, ?, ?) ON CONFLICT (id) DO NOTHING`), saved.ID, saved.RunID, saved.Status,
			nanos(saved.ExpiresAt), doc)
		return created(result, err, "approval", saved.ID)
	})
}

// change reads an approval with its row held, lets fn change it and writes it back in the same transaction, on disk
// before the change is acknowledged. Two answers on one approval are serialized, so exactly one of them wins.
func (s *Store) change(id string, fn func(*store.Approval) error) (store.Approval, error) {
	var held store.Approval
	err := s.tx(s.ctx(), true, func(tx *sql.Tx) error {
		var doc string
		err := tx.QueryRowContext(s.ctx(), s.q(`SELECT doc FROM approvals WHERE id = ?`+s.d.ForUpdate), id).Scan(&doc)
		if err != nil {
			return notFound("approval", id, err)
		}
		if err := decode(doc, &held); err != nil {
			return err
		}
		if err := fn(&held); err != nil {
			return err
		}
		if doc, err = encode(held); err != nil {
			return err
		}
		_, err = tx.ExecContext(s.ctx(), s.q(`UPDATE approvals SET status = ?, doc = ? WHERE id = ?`), held.Status, doc, id)
		return writeErr(err)
	})
	return store.CloneApproval(held), err
}

// AnswerApproval takes one answer by the rules every driver shares. When the store cannot save it, the answer is
// refused with a sentence and the approval stays pending.
func (s *Store) AnswerApproval(id string, a store.Answer) (store.Approval, error) {
	answered, err := s.change(id, func(held *store.Approval) error { return approval.Take(held, a) })
	if err != nil {
		return store.Approval{}, saveRefused(s.name, id, err)
	}
	return answered, nil
}

func saveRefused(name, id string, err error) error {
	if !isWrite(err) {
		return err
	}
	return fmt.Errorf("the answer to approval %s was not saved, as the store %s could not write it, "+
		"and the approval is still pending: %w", id, name, err)
}

// Approval reads one approval whatever its status.
func (s *Store) Approval(id string) (store.Approval, error) {
	var doc string
	err := s.db.QueryRowContext(s.ctx(), s.q(`SELECT doc FROM approvals WHERE id = ?`), id).Scan(&doc)
	if err != nil {
		return store.Approval{}, notFound("approval", id, err)
	}
	var held store.Approval
	err = decode(doc, &held)
	return store.CloneApproval(held), err
}

// PendingApprovals lists the approvals still waiting for answers by the status index, oldest first.
func (s *Store) PendingApprovals() ([]store.Approval, error) {
	rows, err := s.db.QueryContext(s.ctx(), s.q(`SELECT doc FROM approvals WHERE status = ? ORDER BY ord`),
		store.ApprovalPending)
	if err != nil {
		return nil, fmt.Errorf("listing the pending approvals: %w", err)
	}
	defer func() { _ = rows.Close() }()
	pending := []store.Approval{}
	for rows.Next() {
		var held store.Approval
		if err := scanDoc(rows, &held); err != nil {
			return nil, err
		}
		pending = append(pending, store.CloneApproval(held))
	}
	return pending, rows.Err()
}

// AnsweredApprovals lists a page of the approvals no longer pending of waiting runs that hold no live lease.
func (s *Store) AnsweredApprovals(now time.Time, after int64, limit int) ([]store.Approval, int64, error) {
	rows, err := s.db.QueryContext(s.ctx(), s.q(`SELECT a.ord, a.doc FROM approvals a JOIN runs r ON r.id = a.run_id
		LEFT JOIN leases l ON l.scope = ? AND l.lkey = r.id WHERE r.status = ? AND a.status <> ? AND a.ord > ?
		AND (l.until_at IS NULL OR l.until_at <= ?) ORDER BY a.ord LIMIT ?`), store.LeaseRun, store.RunWaiting,
		store.ApprovalPending, after, nanos(now), limit)
	if err != nil {
		return nil, after, fmt.Errorf("listing the answered approvals: %w", err)
	}
	defer func() { _ = rows.Close() }()
	answered := []store.Approval{}
	for rows.Next() {
		var doc string
		var held store.Approval
		if err := errors.Join(rows.Scan(&after, &doc), decode(doc, &held)); err != nil {
			return nil, after, fmt.Errorf("reading an answered approval: %w", err)
		}
		answered = append(answered, store.CloneApproval(held))
	}
	return answered, after, rows.Err()
}

// ExpireApproval moves a pending approval to expired once its deadline has come, and tells whether this call did it.
func (s *Store) ExpireApproval(id string, at time.Time) (store.Approval, bool, error) {
	done := false
	held, err := s.change(id, func(held *store.Approval) error {
		done = approval.Expire(held, at)
		return nil
	})
	return held, done, err
}

// ShiftApproval moves the times of a pending approval on by a duration.
func (s *Store) ShiftApproval(id string, by time.Duration) (store.Approval, error) {
	return s.change(id, func(held *store.Approval) error {
		approval.Shift(held, by)
		return nil
	})
}

// CloseApproval moves a pending approval to expired whatever its deadline, and tells whether this call did it.
func (s *Store) CloseApproval(id string) (store.Approval, bool, error) {
	done := false
	held, err := s.change(id, func(held *store.Approval) error {
		done = approval.Close(held)
		return nil
	})
	return held, done, err
}

// NudgeApproval marks the reminder and the escalation that are due, each once, and lists the ones this call marked.
func (s *Store) NudgeApproval(id string, at time.Time) (store.Approval, []string, error) {
	var marked []string
	held, err := s.change(id, func(held *store.Approval) error {
		marked = approval.Nudge(held, at)
		return nil
	})
	return held, marked, err
}
