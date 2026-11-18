package runlock

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// The run lease: how long one take lasts, how often its holder renews it while it drives, and the waits between
// tries while another holder's lease stands.
const (
	Term      = 30 * time.Second
	Renew     = 10 * time.Second
	firstWait = 50 * time.Millisecond
	mostWait  = 2 * time.Second
)

// Leaser is the store seam of the leases.
type Leaser interface {
	TakeLease(lease store.Lease, now time.Time) (store.Lease, bool, error)
	FreeLease(scope, key, holder string) (bool, error)
	HeldLease(scope, key string, now time.Time) (store.Lease, bool, error)
}

// Clock is the time seam the lease is taken, renewed and waited for through.
type Clock interface {
	Now() time.Time
	Sleep(ctx context.Context, d time.Duration) error
}

// Leases makes a set take each run's store lease with its local lock, as the guard process named by holder.
type Leases struct {
	Store  Leaser
	Holder string
	Clock  Clock
}

// Leased gives the set taking store leases too; nil leases keep it local.
func (s *Set) Leased(leases *Leases) *Set {
	s.leases = leases
	return s
}

// holding is one lease this process holds, renewed until it is let go.
type holding struct {
	leases *Leases
	runID  string
	stop   context.CancelFunc
	done   sync.WaitGroup
	lost   atomic.Bool
}

// hold waits, with a growing pause, until the run's lease is taken, then renews it every Renew until released. A
// store that cannot be read is waited out too, so a run is never driven without its lease.
func (l *Leases) hold(ctx context.Context, runID string) *holding {
	for wait := firstWait; ; wait = min(2*wait, mostWait) {
		if l.take(runID) {
			break
		}
		_ = l.Clock.Sleep(ctx, wait)
	}
	renewing, stop := context.WithCancel(ctx)
	h := &holding{leases: l, runID: runID, stop: stop}
	h.done.Go(func() { h.renew(renewing) })
	return h
}

func (l *Leases) take(runID string) bool {
	now := l.Clock.Now()
	lease := store.Lease{Scope: store.LeaseRun, Key: runID, Holder: l.Holder, Until: now.Add(Term)}
	_, taken, err := l.Store.TakeLease(lease, now)
	return err == nil && taken
}

func (h *holding) renew(ctx context.Context) {
	for h.leases.Clock.Sleep(ctx, Renew) == nil {
		now := h.leases.Clock.Now()
		lease := store.Lease{Scope: store.LeaseRun, Key: h.runID, Holder: h.leases.Holder, Until: now.Add(Term)}
		if _, taken, err := h.leases.Store.TakeLease(lease, now); err == nil && !taken {
			h.lost.Store(true)
			return
		}
	}
}

func (h *holding) release() {
	h.stop()
	h.done.Wait()
	_, _ = h.leases.Store.FreeLease(store.LeaseRun, h.runID, h.leases.Holder)
}

// Lost tells whether this process held a run's lease and another took it over, so nothing more may be written.
func (s *Set) Lost(runID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	h, held := s.held[runID]
	return held && h.lost.Load()
}

// leasedElsewhere tells whether another guard process holds a live lease of the run.
func (s *Set) leasedElsewhere(runID string) bool {
	if s.leases == nil {
		return false
	}
	held, found, err := s.leases.Store.HeldLease(store.LeaseRun, runID, s.leases.Clock.Now())
	return err != nil || (found && held.Holder != s.leases.Holder)
}

// Free tells whether nobody drives a run: no drive here, and no live lease of another guard process.
func (s *Set) Free(runID string) bool {
	return !s.driven(runID) && !s.leasedElsewhere(runID)
}
