// Package stepuptable keeps the step-up gate's challenges in the run database, so every guard replica sees the same
// challenge and a confirmation redeems once across all of them. A challenge is found by its random id, names the person
// and the digest of the one action it is bound to, and expires after minutes; spending it is one conditional update,
// so two redeems racing on two replicas let exactly one through. A held confirmation is cleared when it is spent. The
// table is made on first use as well as by Steps, so a store migrated before it existed takes it without a new
// version, the same statements in the embedded file and in Postgres.
package stepuptable

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
)

// keepUsed is how long a spent or expired challenge is kept past its expiry, so a replay is still answered as used or
// expired rather than unknown.
const keepUsed = time.Hour

// Steps makes the challenge table and its expiry index.
func Steps(nanos string) []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS stepup_challenges (id TEXT PRIMARY KEY, person TEXT NOT NULL, digest TEXT NOT NULL,
			kind TEXT NOT NULL, target TEXT NOT NULL, created ` + nanos + ` NOT NULL, expires ` + nanos + ` NOT NULL,
			used INTEGER NOT NULL, confirmation TEXT NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS stepup_challenges_expires ON stepup_challenges (expires)`,
	}
}

// Down drops the challenge table. Nothing in it is the only copy of anything, so the step down is never refused.
func Down() []string {
	return []string{`DROP TABLE IF EXISTS stepup_challenges`}
}

// Dialect is what the store the table lives in gives it: the database, the placeholder rewriter of its engine and the
// type its times are kept as.
type Dialect struct {
	DB    *sql.DB
	Q     func(query string) string
	Nanos string
}

// Table is the durable challenge store over one database.
type Table struct {
	d    Dialect
	once sync.Once
	err  error
}

// New gives the challenge store over the database the dialect names.
func New(d Dialect) *Table {
	if d.Nanos == "" {
		d.Nanos = "INTEGER"
	}
	return &Table{d: d}
}

var _ stepup.Store = (*Table)(nil)

func (t *Table) ensure(ctx context.Context) error {
	t.once.Do(func() {
		for _, statement := range Steps(t.d.Nanos) {
			if _, err := t.d.DB.ExecContext(ctx, statement); err != nil {
				t.err = fmt.Errorf("the store could not make the step-up table: %w", err)
				return
			}
		}
	})
	return t.err
}

func (t *Table) exec(ctx context.Context, query string, args ...any) (int64, error) {
	if err := t.ensure(ctx); err != nil {
		return 0, err
	}
	done, err := t.d.DB.ExecContext(ctx, t.d.Q(query), args...)
	if err != nil {
		return 0, fmt.Errorf("the store could not write a step-up challenge: %w", err)
	}
	return done.RowsAffected()
}

// SaveChallenge keeps a new challenge, purging those expired more than an hour before it was made.
func (t *Table) SaveChallenge(ctx context.Context, r stepup.Record) error {
	if _, err := t.exec(ctx, `DELETE FROM stepup_challenges WHERE expires < ?`,
		r.CreatedAt.Add(-keepUsed).UnixNano()); err != nil {
		return err
	}
	_, err := t.exec(ctx, `INSERT INTO stepup_challenges (id, person, digest, kind, target, created, expires, used,
		confirmation) VALUES (?, ?, ?, ?, ?, ?, ?, 0, '')`, r.ID, r.Person, r.Digest, string(r.Kind), r.Target,
		r.CreatedAt.UnixNano(), r.ExpiresAt.UnixNano())
	return err
}

// Challenge reads a kept challenge by its id.
func (t *Table) Challenge(ctx context.Context, id string) (stepup.Record, error) {
	if err := t.ensure(ctx); err != nil {
		return stepup.Record{}, err
	}
	r := stepup.Record{ID: id}
	var kind string
	var created, expires, used int64
	err := t.d.DB.QueryRowContext(ctx, t.d.Q(`SELECT person, digest, kind, target, created, expires, used,
		confirmation FROM stepup_challenges WHERE id = ?`), id).
		Scan(&r.Person, &r.Digest, &kind, &r.Target, &created, &expires, &used, &r.Confirmation)
	if errors.Is(err, sql.ErrNoRows) {
		return stepup.Record{}, stepup.ErrUnknown
	}
	if err != nil {
		return stepup.Record{}, fmt.Errorf("reading a step-up challenge: %w", err)
	}
	r.Kind, r.Used = stepup.Kind(kind), used != 0
	r.CreatedAt, r.ExpiresAt = time.Unix(0, created).UTC(), time.Unix(0, expires).UTC()
	return r, nil
}

// HoldConfirmation keeps a confirmation for a challenge that is not spent yet, in one conditional update.
func (t *Table) HoldConfirmation(ctx context.Context, id, confirmation string) error {
	n, err := t.exec(ctx, `UPDATE stepup_challenges SET confirmation = ? WHERE id = ? AND used = 0`, confirmation, id)
	if err != nil {
		return err
	}
	if n != 1 {
		return stepup.ErrUnknown
	}
	return nil
}

// UseChallenge spends a challenge and clears its held confirmation in one conditional update, saying false when it was
// already spent, so exactly one redeem wins on any number of replicas.
func (t *Table) UseChallenge(ctx context.Context, id string) (bool, error) {
	n, err := t.exec(ctx, `UPDATE stepup_challenges SET used = 1, confirmation = '' WHERE id = ? AND used = 0`, id)
	if err != nil {
		return false, err
	}
	if n == 1 {
		return true, nil
	}
	if _, err := t.Challenge(ctx, id); err != nil {
		return false, err
	}
	return false, nil
}
