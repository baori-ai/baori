// Package keeptable keeps the releases a person signed to keep beside one version more, and those a person pulled, each
// with who and when. Only a guard on Lambda makes the tables, outside the numbered versions of the store and at
// their first use.
package keeptable

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"
)

// ErrUnreachable marks releases kept that the database could not read or write.
var ErrUnreachable = errors.New("the releases a person keeps could not be reached")

const create = `CREATE TABLE IF NOT EXISTS kept_releases (digest TEXT PRIMARY KEY, who TEXT NOT NULL,
	at TEXT NOT NULL)`

const createPulled = `CREATE TABLE IF NOT EXISTS pulled_releases (digest TEXT PRIMARY KEY, who TEXT NOT NULL,
	at TEXT NOT NULL)`

// Table is the kept releases over one database.
type Table struct {
	db *sql.DB
	q  func(string) string
}

// Keep is one release a person keeps.
type Keep struct {
	Digest string
	Who    string
	At     time.Time
}

// New gives the kept releases over a database. q rewrites the ? placeholders for the engine.
func New(db *sql.DB, q func(string) string) *Table { return &Table{db: db, q: q} }

func (t *Table) exec(ctx context.Context, statement string, args ...any) error {
	if _, err := t.db.ExecContext(ctx, t.q(statement), args...); err != nil {
		return fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	return nil
}

// Load lists the kept releases.
func (t *Table) Load(ctx context.Context) ([]string, error) {
	if err := t.exec(ctx, create); err != nil {
		return nil, err
	}
	rows, err := t.db.QueryContext(ctx, `SELECT digest FROM kept_releases ORDER BY digest`)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	defer func() { _ = rows.Close() }()
	digests := []string{}
	for rows.Next() {
		var digest string
		if err := rows.Scan(&digest); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
		}
		digests = append(digests, digest)
	}
	return digests, rows.Err()
}

// Keep keeps a release, and drops each kept one that is not among those still needed.
func (t *Table) Keep(ctx context.Context, keep Keep, needed []string) error {
	held, err := t.Load(ctx)
	if err != nil {
		return err
	}
	for _, digest := range held {
		if slices.Contains(needed, digest) {
			continue
		}
		if err := t.exec(ctx, `DELETE FROM kept_releases WHERE digest = ?`, digest); err != nil {
			return err
		}
	}
	return t.exec(ctx, `INSERT INTO kept_releases (digest, who, at) VALUES (?, ?, ?)
		ON CONFLICT (digest) DO NOTHING`, keep.Digest, keep.Who, keep.At.UTC().Format(time.RFC3339))
}

// Pull marks a release as pulled, for good, and says whether it was before.
func (t *Table) Pull(ctx context.Context, pull Keep) (bool, error) {
	before, err := t.Pulled(ctx, pull.Digest)
	if err != nil || before {
		return before, err
	}
	return false, t.exec(ctx, `INSERT INTO pulled_releases (digest, who, at) VALUES (?, ?, ?)
		ON CONFLICT (digest) DO NOTHING`, pull.Digest, pull.Who, pull.At.UTC().Format(time.RFC3339))
}

// Pulled says whether a person pulled a release.
func (t *Table) Pulled(ctx context.Context, digest string) (bool, error) {
	if err := t.exec(ctx, createPulled); err != nil {
		return false, err
	}
	var found int
	row := t.db.QueryRowContext(ctx, t.q(`SELECT COUNT(*) FROM pulled_releases WHERE digest = ?`), digest)
	if err := row.Scan(&found); err != nil {
		return false, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	return found > 0, nil
}
