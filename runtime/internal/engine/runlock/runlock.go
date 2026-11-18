// Package runlock holds one lock per run, which every change to a run takes, and knows which runs a drive holds, so
// work that would wait behind a long drive can be done once the drive lets the run go instead.
package runlock

import (
	"context"
	"maps"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// Set is the locks of every run the engine touched, and the runs being driven now.
type Set struct {
	mu      sync.Mutex
	locks   map[string]*sync.Mutex
	driving map[string]bool
	spawn   func(func())
	leases  *Leases
	held    map[string]*holding
	ops     map[string]string
	ctx     context.Context
}

// New returns a set that runs work it puts off on goroutines spawn starts.
func New(spawn func(func())) *Set {
	return &Set{
		locks: map[string]*sync.Mutex{}, driving: map[string]bool{}, spawn: spawn, held: map[string]*holding{},
		ops: map[string]string{}, ctx: context.Background(),
	}
}

// Within ties every lease the set waits for or renews to a context, so shutting the engine down never waits on one.
func (s *Set) Within(ctx context.Context) *Set {
	s.ctx = ctx
	return s
}

// Of gives the lock of a run.
func (s *Set) Of(runID string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	lock, ok := s.locks[runID]
	if !ok {
		lock = &sync.Mutex{}
		s.locks[runID] = lock
	}
	return lock
}

// Busy tells whether this process holds a run's lock now, without waiting for it.
func (s *Set) Busy(runID string) bool {
	lock := s.Of(runID)
	if !lock.TryLock() {
		return true
	}
	lock.Unlock()
	return false
}

// Claim takes the local lock of a scope and key and, with leases, its store lease, once and without waiting. It says
// whether it took both and gives what lets them go.
func (s *Set) Claim(scope, key string) (func(), bool) {
	lock := s.Of(scope + "/" + key)
	if !lock.TryLock() {
		return nil, false
	}
	if s.leases == nil {
		return lock.Unlock, true
	}
	now := s.leases.Clock.Now()
	lease := store.Lease{Scope: scope, Key: key, Holder: s.leases.Holder, Until: now.Add(Term)}
	if _, taken, err := s.leases.Store.TakeLease(lease, now); err != nil || !taken {
		lock.Unlock()
		return nil, false
	}
	return func() {
		_, _ = s.leases.Store.FreeLease(scope, key, s.leases.Holder)
		lock.Unlock()
	}, true
}

// Lock takes a run's lock and, with leases, the run's store lease, waiting while another guard process holds it live.
// It gives what lets both go.
func (s *Set) Lock(runID string) func() {
	_, unlock := s.Hold(s.ctx, runID)
	return unlock
}

// Hold takes a run's lock and lease as Lock does, and gives a context of the given one that is cancelled once the
// lease is lost, so a drive under it stops before it dispatches another step.
func (s *Set) Hold(ctx context.Context, runID string) (context.Context, func()) {
	lock := s.Of(runID)
	lock.Lock()
	if s.leases == nil {
		return ctx, lock.Unlock
	}
	h := s.leases.hold(ctx, runID)
	s.mu.Lock()
	s.held[runID] = h
	s.mu.Unlock()
	return h.ctx, func() {
		s.mu.Lock()
		delete(s.held, runID)
		maps.DeleteFunc(s.ops, func(_, of string) bool { return of == runID })
		s.mu.Unlock()
		h.release()
		lock.Unlock()
	}
}

// Drive marks a run as being driven until the mark it gives is let go; the caller holds the run's lock.
func (s *Set) Drive(runID string) func() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.driving[runID] = true
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.driving, runID)
	}
}

func (s *Set) driven(runID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.driving[runID]
}

// After runs work under the run's lock now, and tells true, unless a drive holds the lock. Then work runs on a
// spawned goroutine once the drive lets the lock go, told it runs later, and After tells false, so an answer or a
// delivery never waits behind a run being driven. A run another guard process holds the lease of counts as driven.
func (s *Set) After(runID string, work func(later bool)) bool {
	if !s.driven(runID) && !s.leasedElsewhere(runID) {
		defer s.Lock(runID)()
		work(false)
		return true
	}
	s.spawn(func() {
		defer s.Lock(runID)()
		work(true)
	})
	return false
}
