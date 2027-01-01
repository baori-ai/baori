package tokens

import (
	"context"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// ListSignIns lists one page of a connection's sign-ins in a tenant, by actor.
func (s *SQL) ListSignIns(connection, tenant, after string, limit int) ([]store.SignIn, error) {
	rows, err := s.db.QueryContext(context.Background(), s.q(`SELECT `+columns+` FROM sign_ins
		WHERE tenant = ? AND connection = ? AND actor > ? ORDER BY actor LIMIT ?`), tenant, connection, after, limit)
	if err != nil {
		return nil, fmt.Errorf("listing sign-ins: %w", err)
	}
	defer func() { _ = rows.Close() }()
	found := []store.SignIn{}
	for rows.Next() {
		in, err := scan(rows)
		if err != nil {
			return nil, fmt.Errorf("listing sign-ins: %w", err)
		}
		found = append(found, in)
	}
	return found, rows.Err()
}

// CountSignIns counts the people signed in on each connection of one tenant, by name; one with only marked rows has 0.
func (s *SQL) CountSignIns(tenant string) ([]store.SignInCount, error) {
	rows, err := s.db.QueryContext(context.Background(),
		s.q(`SELECT connection, COUNT(CASE WHEN needs_sign_in = 0 THEN 1 END) FROM sign_ins
		WHERE tenant = ? GROUP BY connection ORDER BY connection`), tenant)
	if err != nil {
		return nil, fmt.Errorf("counting sign-ins: %w", err)
	}
	defer func() { _ = rows.Close() }()
	found := []store.SignInCount{}
	for rows.Next() {
		var count store.SignInCount
		if err := rows.Scan(&count.Connection, &count.People); err != nil {
			return nil, fmt.Errorf("counting sign-ins: %w", err)
		}
		found = append(found, count)
	}
	return found, rows.Err()
}

// LockSignIn takes the refresh lock by compare and set: it inserts it, or takes it over when its lease passed.
func (s *SQL) LockSignIn(connection, tenant, actor, holder string, now, until time.Time) (bool, error) {
	n, err := s.exec(`INSERT INTO signin_locks (tenant, connection, actor, holder, lease_until) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (tenant, connection, actor) DO UPDATE SET holder = excluded.holder,
		lease_until = excluded.lease_until WHERE signin_locks.lease_until <= ?`,
		tenant, connection, actor, holder, until.UnixNano(), now.UnixNano())
	return n == 1, err
}

// UnlockSignIn lets the lock go when the holder still has it.
func (s *SQL) UnlockSignIn(connection, tenant, actor, holder string) error {
	_, err := s.exec(`DELETE FROM signin_locks WHERE tenant = ? AND connection = ? AND actor = ? AND holder = ?`,
		tenant, connection, actor, holder)
	return err
}

var _ store.SignIns = (*SQL)(nil)
