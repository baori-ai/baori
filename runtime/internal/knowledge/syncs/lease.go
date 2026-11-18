package syncs

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/runlock"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/store"
)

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

// lease takes the set's store lease on the run lease's term, refused as a sync running when another guard process
// holds it, and renews it every runlock.Renew while the sync runs, so a sync whose process died frees the set within
// one term. It gives a context cancelled once the lease is lost, and what lets the lease go, which tells whether it
// was lost.
func (s *Service) lease(ctx context.Context, name string) (context.Context, func() bool, error) {
	if s.Leases == nil {
		return ctx, func() bool { return false }, nil
	}
	if err := s.take(name); err != nil {
		return nil, nil, err
	}
	held, lose := context.WithCancel(ctx)
	var lost atomic.Bool
	var renewing sync.WaitGroup
	renewing.Go(func() {
		tick := time.NewTicker(runlock.Renew)
		defer tick.Stop()
		for {
			select {
			case <-held.Done():
				return
			case <-tick.C:
			}
			if s.take(name) != nil {
				lost.Store(true)
				lose()
				return
			}
		}
	})
	return held, func() bool {
		lose()
		renewing.Wait()
		_, _ = s.Leases.Store.FreeLease(store.LeaseSync, name, s.Leases.Holder)
		return lost.Load()
	}, nil
}

// take takes or renews the set's store lease for one term.
func (s *Service) take(name string) error {
	now := s.now()
	held := store.Lease{Scope: store.LeaseSync, Key: name, Holder: s.Leases.Holder, Until: now.Add(runlock.Term)}
	_, taken, err := s.Leases.Store.TakeLease(held, now)
	if err != nil {
		return fmt.Errorf("taking the sync lease of %s: %w", name, err)
	}
	if !taken {
		return fmt.Errorf("%w: %s", knowledge.ErrSyncing, name)
	}
	return nil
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
