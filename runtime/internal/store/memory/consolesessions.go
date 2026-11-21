package memory

import (
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// Console keeps console pending flows, sessions and used nonces in this process, gone when the guard stops, for fakes
// and tests.
type Console struct {
	mu       sync.Mutex
	pending  map[string]store.ConsolePending
	sessions map[string]store.ConsoleSession
	nonces   map[string]time.Time
}

// NewConsole gives an empty console store.
func NewConsole() *Console {
	return &Console{
		pending:  map[string]store.ConsolePending{},
		sessions: map[string]store.ConsoleSession{},
		nonces:   map[string]time.Time{},
	}
}

// SaveConsolePending keeps a pending console sign-in.
func (c *Console) SaveConsolePending(p store.ConsolePending) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pending[p.Digest] = p
	return nil
}

// TakeConsolePending purges the expired pending sign-ins and removes the one asked for.
func (c *Console) TakeConsolePending(digest string, now time.Time) (store.ConsolePending, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, p := range c.pending {
		if !now.Before(p.ExpiresAt) {
			delete(c.pending, key)
		}
	}
	p, ok := c.pending[digest]
	if !ok {
		return store.ConsolePending{}, store.ErrNotFound
	}
	delete(c.pending, digest)
	return p, nil
}

// SaveConsoleSession keeps a console session, replacing any row of the same digest.
func (c *Console) SaveConsoleSession(s store.ConsoleSession) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sessions[s.Digest] = s
	return nil
}

// RenewConsoleSession reads a live session and moves its idle bound, never past the absolute bound, so the idle bound
// always wins.
func (c *Console) RenewConsoleSession(digest string, now, idleAt time.Time) (store.ConsoleSession, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.sessions[digest]
	if !ok {
		return store.ConsoleSession{}, store.ErrNotFound
	}
	if !now.Before(s.IdleAt) || !now.Before(s.AbsoluteAt) {
		delete(c.sessions, digest)
		return store.ConsoleSession{}, store.ErrNotFound
	}
	s.IdleAt = idleAt
	if s.IdleAt.After(s.AbsoluteAt) {
		s.IdleAt = s.AbsoluteAt
	}
	c.sessions[digest] = s
	return s, nil
}

// DropConsoleSession removes a session by its digest.
func (c *Console) DropConsoleSession(digest string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.sessions, digest)
	return nil
}

// RecordConsoleNonce records a nonce's first use until it expires and says whether this was its first use.
func (c *Console) RecordConsoleNonce(digest string, now, expiresAt time.Time) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, until := range c.nonces {
		if !now.Before(until) {
			delete(c.nonces, key)
		}
	}
	if _, seen := c.nonces[digest]; seen {
		return false, nil
	}
	c.nonces[digest] = expiresAt
	return true, nil
}
