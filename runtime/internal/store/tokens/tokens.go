package tokens

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// SQL is the sign-in half of a SQL store, over the store's own database.
type SQL struct {
	db       *sql.DB
	numbered bool
}

// New gives the sign-ins over a database, numbering placeholders as $1, $2 where the engine wants them.
func New(db *sql.DB, numbered bool) *SQL {
	return &SQL{db: db, numbered: numbered}
}

func (s *SQL) q(query string) string {
	if !s.numbered {
		return query
	}
	return Numbered(query)
}

// Numbered rewrites ? placeholders as $1, $2, for an engine that numbers them.
func Numbered(query string) string {
	var b strings.Builder
	n := 0
	for _, r := range query {
		if r != '?' {
			b.WriteRune(r)
			continue
		}
		n++
		b.WriteString("$" + strconv.Itoa(n))
	}
	return b.String()
}

func (s *SQL) exec(query string, args ...any) (int64, error) {
	done, err := s.db.ExecContext(context.Background(), s.q(query), args...)
	if err != nil {
		return 0, fmt.Errorf("the store could not save the sign-in: %w", err)
	}
	return done.RowsAffected()
}

// SavePending keeps a pending sign-in.
func (s *SQL) SavePending(p store.Pending) error {
	_, err := s.exec(`INSERT INTO signin_pending (kind, digest, connection, tenant, actor, verifier, expires)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, p.Kind, p.Digest, p.Connection, p.Tenant, p.Actor, p.Verifier,
		p.ExpiresAt.UnixNano())
	return err
}

// TakePending purges the expired pending rows, then removes the one asked for in a single delete-returning write.
func (s *SQL) TakePending(kind, digest string, now time.Time) (store.Pending, error) {
	if _, err := s.exec(`DELETE FROM signin_pending WHERE expires <= ?`, now.UnixNano()); err != nil {
		return store.Pending{}, err
	}
	p := store.Pending{Kind: kind, Digest: digest}
	var expires int64
	err := s.db.QueryRowContext(context.Background(), s.q(`DELETE FROM signin_pending WHERE kind = ? AND digest = ?
		RETURNING connection, tenant, actor, verifier, expires`), kind, digest).
		Scan(&p.Connection, &p.Tenant, &p.Actor, &p.Verifier, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return store.Pending{}, store.ErrNotFound
	}
	if err != nil {
		return store.Pending{}, fmt.Errorf("reading a pending sign-in: %w", err)
	}
	p.ExpiresAt = time.Unix(0, expires).UTC()
	return p, nil
}

// SaveSignIn keeps a sign-in, replacing the row of its tenant, connection and actor.
func (s *SQL) SaveSignIn(in store.SignIn) error {
	_, err := s.exec(`INSERT INTO sign_ins (tenant, connection, actor, sealed, scopes, expires_at, needs_sign_in,
		signed_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (tenant, connection, actor) DO UPDATE SET
		sealed = excluded.sealed, scopes = excluded.scopes, expires_at = excluded.expires_at,
		needs_sign_in = excluded.needs_sign_in, signed_at = excluded.signed_at`, in.Tenant, in.Connection, in.Actor,
		in.Sealed, strings.Join(in.Scopes, " "), in.ExpiresAt.UnixNano(), flag(in.NeedsSignIn), in.At.UnixNano())
	return err
}

func flag(on bool) int {
	if on {
		return 1
	}
	return 0
}

const columns = `connection, tenant, actor, sealed, scopes, expires_at, needs_sign_in, signed_at`

func scan(row interface{ Scan(...any) error }) (store.SignIn, error) {
	var in store.SignIn
	var scopes string
	var expires, at int64
	var needs int
	err := row.Scan(&in.Connection, &in.Tenant, &in.Actor, &in.Sealed, &scopes, &expires, &needs, &at)
	in.Scopes = strings.Fields(scopes)
	in.ExpiresAt, in.At, in.NeedsSignIn = time.Unix(0, expires).UTC(), time.Unix(0, at).UTC(), needs == 1
	return in, err
}

// ReadSignIn reads one sign-in.
func (s *SQL) ReadSignIn(connection, tenant, actor string) (store.SignIn, error) {
	in, err := scan(s.db.QueryRowContext(context.Background(), s.q(`SELECT `+columns+` FROM sign_ins
		WHERE tenant = ? AND connection = ? AND actor = ?`), tenant, connection, actor))
	if errors.Is(err, sql.ErrNoRows) {
		return store.SignIn{}, store.ErrNotFound
	}
	if err != nil {
		return store.SignIn{}, fmt.Errorf("reading a sign-in: %w", err)
	}
	return in, nil
}

// RenewSignIn updates the row read in place and never inserts one.
func (s *SQL) RenewSignIn(in store.SignIn, was string) error {
	n, err := s.exec(`UPDATE sign_ins SET sealed = ?, expires_at = ? WHERE tenant = ? AND connection = ? AND actor = ?
		AND sealed = ?`, in.Sealed, in.ExpiresAt.UnixNano(), in.Tenant, in.Connection, in.Actor, was)
	if err == nil && n == 0 {
		err = store.ErrNotFound
	}
	return err
}

// MarkNeedsSignIn sets the flag on the row read in one write.
func (s *SQL) MarkNeedsSignIn(connection, tenant, actor, was string) error {
	n, err := s.exec(`UPDATE sign_ins SET needs_sign_in = 1 WHERE tenant = ? AND connection = ? AND actor = ?
		AND sealed = ?`, tenant, connection, actor, was)
	if err == nil && n == 0 {
		err = store.ErrNotFound
	}
	return err
}

// DeleteSignIn removes the row and its lock for good.
func (s *SQL) DeleteSignIn(connection, tenant, actor string) (bool, error) {
	if _, err := s.exec(`DELETE FROM signin_locks WHERE tenant = ? AND connection = ? AND actor = ?`,
		tenant, connection, actor); err != nil {
		return false, err
	}
	n, err := s.exec(`DELETE FROM sign_ins WHERE tenant = ? AND connection = ? AND actor = ?`, tenant, connection, actor)
	return n == 1, err
}

// DeleteSignIns removes every sign-in of a tenant, of one connection or of all when connection is empty.
func (s *SQL) DeleteSignIns(connection, tenant string) (int, error) {
	where := ` WHERE tenant = ? AND (connection = ? OR ? = '')`
	if _, err := s.exec(`DELETE FROM signin_locks`+where, tenant, connection, connection); err != nil {
		return 0, err
	}
	n, err := s.exec(`DELETE FROM sign_ins`+where, tenant, connection, connection)
	return int(n), err
}
