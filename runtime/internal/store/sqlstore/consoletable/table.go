// Package consoletable is the console sign-in half of one SQL store: the pending flows by the digest of their
// single-use state, the live sessions by the digest of their cookie value with a last-seen idle bound and an absolute
// bound, and the used ID-token nonces, the same tables and statements in the embedded file and in Postgres.
package consoletable

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// Steps is a new version of every SQL store: the console pending flows by digest, one session per digest with its
// scope and its idle and absolute bounds, and the used ID-token nonces, each swept by an expiry index.
func Steps(nanos string) []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS console_pending (digest TEXT PRIMARY KEY, nonce TEXT NOT NULL, verifier TEXT NOT NULL,
			redirect TEXT NOT NULL, back TEXT NOT NULL, expires ` + nanos + ` NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS console_pending_expires ON console_pending (expires)`,
		`CREATE TABLE IF NOT EXISTS console_sessions (digest TEXT PRIMARY KEY, issuer TEXT NOT NULL, subject TEXT NOT NULL,
			environment TEXT NOT NULL, company TEXT NOT NULL, auth_time ` + nanos + ` NOT NULL,
			idle_at ` + nanos + ` NOT NULL, absolute_at ` + nanos + ` NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS console_sessions_absolute ON console_sessions (absolute_at)`,
		`CREATE TABLE IF NOT EXISTS console_nonces (digest TEXT PRIMARY KEY, expires ` + nanos + ` NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS console_nonces_expires ON console_nonces (expires)`,
	}
}

// Down undoes the console tables. Nothing in them is the only copy, so the step down is never refused.
func Down() []string {
	return []string{
		`DROP TABLE IF EXISTS console_nonces`, `DROP TABLE IF EXISTS console_sessions`,
		`DROP TABLE IF EXISTS console_pending`,
	}
}

// Dialect is what the store the table lives in gives it: the database and the placeholder rewriter of its engine.
type Dialect struct {
	DB *sql.DB
	Q  func(query string) string
}

// Table is the console store over one database.
type Table struct {
	d Dialect
}

// New gives the console store over the database the dialect names.
func New(d Dialect) *Table {
	return &Table{d: d}
}

var _ store.ConsoleSessions = (*Table)(nil)

func (t *Table) exec(query string, args ...any) (int64, error) {
	done, err := t.d.DB.ExecContext(context.Background(), t.d.Q(query), args...)
	if err != nil {
		return 0, fmt.Errorf("the store could not write the console sign-in: %w", err)
	}
	return done.RowsAffected()
}

// SaveConsolePending keeps a pending console sign-in, replacing any row of the same digest.
func (t *Table) SaveConsolePending(p store.ConsolePending) error {
	_, err := t.exec(`INSERT INTO console_pending (digest, nonce, verifier, redirect, back, expires)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (digest) DO UPDATE SET nonce = excluded.nonce,
		verifier = excluded.verifier, redirect = excluded.redirect, back = excluded.back, expires = excluded.expires`,
		p.Digest, p.Nonce, p.Verifier, p.Redirect, p.Back, p.ExpiresAt.UnixNano())
	return err
}

// TakeConsolePending purges the expired pending rows, then removes the one asked for in a single delete-returning
// write.
func (t *Table) TakeConsolePending(digest string, now time.Time) (store.ConsolePending, error) {
	if _, err := t.exec(`DELETE FROM console_pending WHERE expires <= ?`, now.UnixNano()); err != nil {
		return store.ConsolePending{}, err
	}
	p := store.ConsolePending{Digest: digest}
	var expires int64
	err := t.d.DB.QueryRowContext(context.Background(), t.d.Q(`DELETE FROM console_pending WHERE digest = ?
		RETURNING nonce, verifier, redirect, back, expires`), digest).
		Scan(&p.Nonce, &p.Verifier, &p.Redirect, &p.Back, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return store.ConsolePending{}, store.ErrNotFound
	}
	if err != nil {
		return store.ConsolePending{}, fmt.Errorf("reading a pending console sign-in: %w", err)
	}
	p.ExpiresAt = time.Unix(0, expires).UTC()
	return p, nil
}

// SaveConsoleSession keeps a console session, replacing any row of the same digest.
func (t *Table) SaveConsoleSession(s store.ConsoleSession) error {
	_, err := t.exec(`INSERT INTO console_sessions
		(digest, issuer, subject, environment, company, auth_time, idle_at, absolute_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (digest) DO UPDATE SET issuer = excluded.issuer,
		subject = excluded.subject, environment = excluded.environment, company = excluded.company,
		auth_time = excluded.auth_time, idle_at = excluded.idle_at, absolute_at = excluded.absolute_at`,
		s.Digest, s.Issuer, s.Subject, s.Environment, s.Company, s.AuthTime.UnixNano(), s.IdleAt.UnixNano(),
		s.AbsoluteAt.UnixNano())
	return err
}

// RenewConsoleSession moves a live session's idle bound, never past the absolute bound, in one conditional write, so
// the idle bound always wins and an idle or over-age session is never given.
func (t *Table) RenewConsoleSession(digest string, now, idleAt time.Time) (store.ConsoleSession, error) {
	s := store.ConsoleSession{Digest: digest}
	var auth, idle, absolute int64
	err := t.d.DB.QueryRowContext(context.Background(), t.d.Q(`UPDATE console_sessions
		SET idle_at = CASE WHEN ? > absolute_at THEN absolute_at ELSE ? END
		WHERE digest = ? AND idle_at > ? AND absolute_at > ?
		RETURNING issuer, subject, environment, company, auth_time, idle_at, absolute_at`),
		idleAt.UnixNano(), idleAt.UnixNano(), digest, now.UnixNano(), now.UnixNano()).
		Scan(&s.Issuer, &s.Subject, &s.Environment, &s.Company, &auth, &idle, &absolute)
	if errors.Is(err, sql.ErrNoRows) {
		return store.ConsoleSession{}, store.ErrNotFound
	}
	if err != nil {
		return store.ConsoleSession{}, fmt.Errorf("reading a console session: %w", err)
	}
	s.AuthTime, s.IdleAt, s.AbsoluteAt = time.Unix(0, auth).UTC(), time.Unix(0, idle).UTC(), time.Unix(0, absolute).UTC()
	return s, nil
}

// DropConsoleSession removes a session by its digest.
func (t *Table) DropConsoleSession(digest string) error {
	_, err := t.exec(`DELETE FROM console_sessions WHERE digest = ?`, digest)
	return err
}

// RecordConsoleNonce records a nonce's first use until it expires and says whether this was its first use, purging the
// expired nonces on the way.
func (t *Table) RecordConsoleNonce(digest string, now, expiresAt time.Time) (bool, error) {
	if _, err := t.exec(`DELETE FROM console_nonces WHERE expires <= ?`, now.UnixNano()); err != nil {
		return false, err
	}
	n, err := t.exec(`INSERT INTO console_nonces (digest, expires) VALUES (?, ?) ON CONFLICT (digest) DO NOTHING`,
		digest, expiresAt.UnixNano())
	return n == 1, err
}
