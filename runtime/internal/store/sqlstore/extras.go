package sqlstore

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/claimtable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/consoletable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/controltable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/desktable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/learntable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/looptable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/runsearch"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/spendtable"
	"github.com/baori-ai/baori/runtime/internal/store/tokens"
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
		s.scopeOf(scope), key).Scan(&held.Digest, &held.RunID, &expires)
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
			expires = excluded.expires`), s.scopeOf(record.Scope), record.Key, record.Digest, record.RunID,
			nanos(record.Expires))
		return writeErr(err)
	})
}

// ClaimRepeat forgets an expired record of the key, then inserts a pending record unless one holds the key, in one
// transaction, so of two guards on one database exactly one claims it. Otherwise it gives the record that holds it.
func (s *Store) ClaimRepeat(claim store.Repeat, now time.Time) (store.Repeat, bool, error) {
	claimed := false
	err := s.tx(s.ctx(), true, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(s.ctx(), s.q(`DELETE FROM repeats WHERE scope = ? AND rkey = ? AND expires <= ?`),
			s.scopeOf(claim.Scope), claim.Key, nanos(now))
		if err != nil {
			return writeErr(err)
		}
		done, err := tx.ExecContext(s.ctx(), s.q(`INSERT INTO repeats (scope, rkey, digest, run_id, expires)
			VALUES (?, ?, ?, '', ?) ON CONFLICT (scope, rkey) DO NOTHING`),
			s.scopeOf(claim.Scope), claim.Key, claim.Digest, nanos(claim.Expires))
		if err != nil {
			return writeErr(err)
		}
		inserted, err := done.RowsAffected()
		claimed = inserted == 1
		return writeErr(err)
	})
	if err != nil || claimed {
		claim.RunID = ""
		return claim, claimed, err
	}
	held, found, err := s.Repeat(claim.Scope, claim.Key, now)
	if err == nil && !found {
		err = fmt.Errorf("%w: the repeat key was claimed and let go at once", ErrWrite)
	}
	return held, false, err
}

// SettleRepeat keeps the run of a claim only while the key still holds that pending claim, by its lease, in one
// conditional update, so a claim another guard took over is never overwritten by its old holder.
func (s *Store) SettleRepeat(record store.Repeat, lease time.Time) (bool, error) {
	settled := false
	err := s.tx(s.ctx(), true, func(tx *sql.Tx) error {
		done, err := tx.ExecContext(s.ctx(), s.q(`UPDATE repeats SET digest = ?, run_id = ?, expires = ?
			WHERE scope = ? AND rkey = ? AND run_id = '' AND expires = ?`), record.Digest, record.RunID,
			nanos(record.Expires), s.scopeOf(record.Scope), record.Key, nanos(lease))
		if err != nil {
			return writeErr(err)
		}
		changed, err := done.RowsAffected()
		settled = changed == 1
		return writeErr(err)
	})
	return settled, err
}

// ForgetRepeat drops the pending claim of a repeat key whose run did not start, only while it is the claim with the
// lease given.
func (s *Store) ForgetRepeat(scope, key string, lease time.Time) error {
	return s.tx(s.ctx(), true, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(s.ctx(), s.q(`DELETE FROM repeats WHERE scope = ? AND rkey = ? AND run_id = ''
			AND expires = ?`), s.scopeOf(scope), key, nanos(lease))
		return writeErr(err)
	})
}

// BucketSteps is version 4 of every SQL store: each rate limit bucket as the time it is full again.
func BucketSteps(nanos string) []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS buckets (id TEXT PRIMARY KEY, full_at ` + nanos + ` NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS buckets_full ON buckets (full_at)`,
	}
}

// spendVersion is the schema version that adds the month spend tables.
const spendVersion = 8

// claimVersion is the schema version that adds the leases and the ticket answers.
const claimVersion = 9

// controlVersion is the schema version that adds the control state and the record of controls.
const controlVersion = 10

// deskVersion is the schema version that adds the front desk and the ticket answers received index.
const deskVersion = 11

// loopVersion is the schema version that adds the loop checkpoints and their item results.
const loopVersion = 12

// consoleVersion is the schema version that adds the console sign-in's pending flows, sessions and used nonces.
const consoleVersion = 13

// searchVersion is the schema version that adds the columns a run search reads.
const searchVersion = 6

// learningVersion is the schema version that adds the run tenant, the entry versions, Momo's tables and the picture.
const learningVersion = 14

// downOf undoes a schema version, by the version it takes the store back from.
func downOf(version int) ([]string, bool) {
	downs := map[int][]string{
		4: {`DROP TABLE IF EXISTS buckets`}, 5: tokens.Down(), 6: runsearch.Down(), 7: ReReadDown(),
		8: spendtable.Down(), claimVersion: claimtable.Down(), controlVersion: controltable.Down(),
		deskVersion: desktable.Down(), loopVersion: looptable.Down(), consoleVersion: consoletable.Down(),
		learningVersion: learntable.Version14Down(),
	}
	down, ok := downs[version]
	return down, ok
}

// StepDown takes the schema back one version, in one transaction, so a guard that knows only the version before can
// open the store. Only a version that is purely additive has a way down.
func (s *Store) StepDown(ctx context.Context) error {
	found, err := s.Version(ctx)
	if err != nil {
		return err
	}
	statements, known := downOf(found)
	if !known {
		return fmt.Errorf("the store %s is at schema version %d, which has no way down", s.name, found)
	}
	return s.tx(ctx, true, func(tx *sql.Tx) error {
		if err := refuseDown(ctx, tx, found, s.name); err != nil {
			return err
		}
		for _, statement := range append(statements, `DELETE FROM baori_schema`) {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return fmt.Errorf("taking %s back to schema version %d: %w", s.name, found-1, err)
			}
		}
		_, err := tx.ExecContext(ctx, s.q(`INSERT INTO baori_schema (version) VALUES (?)`), found-1)
		return err
	})
}

func refuseDown(ctx context.Context, tx *sql.Tx, version int, name string) error {
	switch version {
	case spendVersion:
		return spendtable.RefuseDown(ctx, tx, name)
	case claimVersion:
		return claimtable.RefuseDown(ctx, tx, name)
	case controlVersion:
		return controltable.RefuseDown(ctx, tx, name)
	case loopVersion:
		return looptable.RefuseDown(ctx, tx, name)
	case learningVersion:
		return learntable.RefuseDown(ctx, tx, name)
	}
	return nil
}

// TakeToken reads a bucket, and for a take that spends, sweeps a bounded batch of full buckets, then reads the bucket
// and spends a token of it in one transaction. It inserts the bucket first, so it holds the row, or the file, before
// it reads, and of two guards on one database each sees the other's spend.
func (s *Store) TakeToken(take store.Take) (store.Taken, error) {
	if !take.Spend {
		next, held, err := s.bucket(s.db, take, "")
		_, taken := store.Spent(next, held, take)
		return taken, err
	}
	var taken store.Taken
	err := s.tx(s.ctx(), false, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(s.ctx(), s.q(`DELETE FROM buckets WHERE id IN
			(SELECT id FROM buckets WHERE full_at <= ? ORDER BY full_at LIMIT ?)`), nanos(take.Now), sweepBatch)
		if err == nil {
			_, err = tx.ExecContext(s.ctx(), s.q(`INSERT INTO buckets (id, full_at) VALUES (?, 0)
				ON CONFLICT (id) DO NOTHING`), bucketID(take))
		}
		if err != nil {
			return writeErr(err)
		}
		next, held, err := s.bucket(tx, take, s.d.ForUpdate)
		if err != nil {
			return err
		}
		if next, taken = store.Spent(next, held, take); taken.OK {
			_, err = tx.ExecContext(s.ctx(), s.q(`UPDATE buckets SET full_at = ? WHERE id = ?`), nanos(next), bucketID(take))
		}
		return writeErr(err)
	})
	return taken, err
}

// scopeOf gives a repeat scope as the engine keeps it: as it is, or as hex where text refuses its NUL.
func (s *Store) scopeOf(scope string) string {
	if !s.d.HexScopes {
		return scope
	}
	return "hex:" + hex.EncodeToString([]byte(scope))
}

// bucketID keys a bucket by the hex sha256 of its id, which holds a key name and a NUL that Postgres text refuses.
func bucketID(take store.Take) string {
	sum := sha256.Sum256([]byte(take.ID))
	return hex.EncodeToString(sum[:])
}

type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func (s *Store) bucket(on querier, take store.Take, lock string) (time.Time, bool, error) {
	var fullAt int64
	err := on.QueryRowContext(s.ctx(), s.q(`SELECT full_at FROM buckets WHERE id = ?`+lock), bucketID(take)).Scan(&fullAt)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("%w: reading a rate limit bucket: %w", ErrWrite, err)
	}
	return timeOf(fullAt), true, nil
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

// TableParts gives the database, the transaction runner and the placeholder rewriter of the store, so the version 14
// table packages build their Dialect over it.
func (s *Store) TableParts() (*sql.DB, func(context.Context, bool, func(*sql.Tx) error) error, func(string) string) {
	return s.db, s.tx, s.q
}

// PinnedRuns counts the runs that are not finished by the release they started on, inside the database.
func (s *Store) PinnedRuns() (store.PinnedRuns, error) {
	return s.searchDB().Pinned(s.ctx(), s.d.Field(releaseField))
}

// RunsOn lists the runs that are not finished and started on a release, by id.
func (s *Store) RunsOn(digest, after string, limit int) ([]string, error) {
	return s.searchDB().On(s.ctx(), s.d.Field(releaseField), digest, runsearch.Page{After: after, Limit: limit})
}
