package memory

import (
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

type signInLock struct {
	holder string
	until  time.Time
}

// SignIns keeps connection sign-ins in this process, gone when the guard stops, for fakes and tests.
type SignIns struct {
	mu      sync.Mutex
	pending map[string]store.Pending
	rows    map[string]store.SignIn
	locks   map[string]signInLock
}

// NewSignIns gives empty sign-ins.
func NewSignIns() *SignIns {
	return &SignIns{pending: map[string]store.Pending{}, rows: map[string]store.SignIn{}, locks: map[string]signInLock{}}
}

func rowKey(connection, tenant, actor string) string {
	return strings.Join([]string{tenant, connection, actor}, "\x00")
}

// SavePending keeps a pending sign-in.
func (s *SignIns) SavePending(p store.Pending) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending[p.Kind+"\x00"+p.Digest] = p
	return nil
}

// TakePending purges the expired pending sign-ins and removes the one asked for.
func (s *SignIns) TakePending(kind, digest string, now time.Time) (store.Pending, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, p := range s.pending {
		if !now.Before(p.ExpiresAt) {
			delete(s.pending, key)
		}
	}
	p, ok := s.pending[kind+"\x00"+digest]
	if !ok {
		return store.Pending{}, store.ErrNotFound
	}
	delete(s.pending, kind+"\x00"+digest)
	return p, nil
}

// SaveSignIn keeps a sign-in in its one row.
func (s *SignIns) SaveSignIn(in store.SignIn) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	in.Scopes = slices.Clone(in.Scopes)
	s.rows[rowKey(in.Connection, in.Tenant, in.Actor)] = in
	return nil
}

// ReadSignIn reads one sign-in.
func (s *SignIns) ReadSignIn(connection, tenant, actor string) (store.SignIn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	in, ok := s.rows[rowKey(connection, tenant, actor)]
	if !ok {
		return store.SignIn{}, store.ErrNotFound
	}
	in.Scopes = slices.Clone(in.Scopes)
	return in, nil
}

// RenewSignIn updates the row read when it is still there.
func (s *SignIns) RenewSignIn(in store.SignIn, was string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := rowKey(in.Connection, in.Tenant, in.Actor)
	kept, ok := s.rows[key]
	if !ok || kept.Sealed != was {
		return store.ErrNotFound
	}
	kept.Sealed, kept.ExpiresAt = in.Sealed, in.ExpiresAt
	s.rows[key] = kept
	return nil
}

// MarkNeedsSignIn sets the flag on the row read.
func (s *SignIns) MarkNeedsSignIn(connection, tenant, actor, was string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := rowKey(connection, tenant, actor)
	in, ok := s.rows[key]
	if !ok || in.Sealed != was {
		return store.ErrNotFound
	}
	in.NeedsSignIn = true
	s.rows[key] = in
	return nil
}

// DeleteSignIn removes the row and its lock.
func (s *SignIns) DeleteSignIn(connection, tenant, actor string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := rowKey(connection, tenant, actor)
	_, ok := s.rows[key]
	delete(s.rows, key)
	delete(s.locks, key)
	return ok, nil
}

// DeleteSignIns removes every sign-in of a tenant, of one connection or of all when connection is empty.
func (s *SignIns) DeleteSignIns(connection, tenant string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for key, in := range s.rows {
		if in.Tenant == tenant && (connection == "" || in.Connection == connection) {
			delete(s.rows, key)
			delete(s.locks, key)
			n++
		}
	}
	return n, nil
}

// ListSignIns lists one page of a connection's sign-ins in a tenant, by actor.
func (s *SignIns) ListSignIns(connection, tenant, after string, limit int) ([]store.SignIn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	found := []store.SignIn{}
	for _, in := range s.rows {
		if in.Tenant == tenant && in.Connection == connection && in.Actor > after {
			found = append(found, in)
		}
	}
	slices.SortFunc(found, func(a, b store.SignIn) int { return strings.Compare(a.Actor, b.Actor) })
	return found[:min(limit, len(found))], nil
}

// CountSignIns counts the people signed in on each connection of one tenant, by name; one with only marked rows has 0.
func (s *SignIns) CountSignIns(tenant string) ([]store.SignInCount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	counts := map[string]int{}
	for _, in := range s.rows {
		if in.Tenant != tenant {
			continue
		}
		signedIn := 1
		if in.NeedsSignIn {
			signedIn = 0
		}
		counts[in.Connection] += signedIn
	}
	found := []store.SignInCount{}
	for _, name := range slices.Sorted(maps.Keys(counts)) {
		found = append(found, store.SignInCount{Connection: name, People: counts[name]})
	}
	return found, nil
}

// LockSignIn takes the refresh lock when it is free or its lease passed.
func (s *SignIns) LockSignIn(connection, tenant, actor, holder string, now, until time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := rowKey(connection, tenant, actor)
	if held, ok := s.locks[key]; ok && now.Before(held.until) {
		return false, nil
	}
	s.locks[key] = signInLock{holder: holder, until: until}
	return true, nil
}

// UnlockSignIn lets the lock go when the holder still has it.
func (s *SignIns) UnlockSignIn(connection, tenant, actor, holder string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := rowKey(connection, tenant, actor)
	if s.locks[key].holder == holder {
		delete(s.locks, key)
	}
	return nil
}
