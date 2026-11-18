package syncs

import (
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// LeaseTerm is how long a scheduled sync holds its set's store lease at most: a sync whose process died frees the set
// once it lapses.
const LeaseTerm = time.Hour

// Leaser is the store seam of the sync leases.
type Leaser interface {
	TakeLease(lease store.Lease, now time.Time) (store.Lease, bool, error)
	FreeLease(scope, key, holder string) (bool, error)
	HeldLease(scope, key string, now time.Time) (store.Lease, bool, error)
}

// Leases makes a scheduled sync hold its set's store lease, as the guard process named by holder, so two guard
// processes on one store never sync one set at once.
type Leases struct {
	Store  Leaser
	Holder string
}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

// lease takes the set's store lease, refused as a sync running when another guard process holds it. It gives what lets
// it go.
func (s *Service) lease(name string) (func(), error) {
	if s.Leases == nil {
		return func() {}, nil
	}
	now := s.now()
	held := store.Lease{Scope: store.LeaseSync, Key: name, Holder: s.Leases.Holder, Until: now.Add(LeaseTerm)}
	_, taken, err := s.Leases.Store.TakeLease(held, now)
	if err != nil {
		return nil, fmt.Errorf("taking the sync lease of %s: %w", name, err)
	}
	if !taken {
		return nil, fmt.Errorf("%w: %s", knowledge.ErrSyncing, name)
	}
	return func() { _, _ = s.Leases.Store.FreeLease(store.LeaseSync, name, s.Leases.Holder) }, nil
}

// leasedElsewhere tells whether another guard process holds the set's live sync lease; a store that cannot be read
// counts as held.
func (s *Service) leasedElsewhere(name string) bool {
	if s.Leases == nil {
		return false
	}
	held, found, err := s.Leases.Store.HeldLease(store.LeaseSync, name, s.now())
	return err != nil || (found && held.Holder != s.Leases.Holder)
}
