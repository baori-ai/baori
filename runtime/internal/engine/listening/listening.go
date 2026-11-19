// Package listening hands what the store settled for an approval, an expiry or a nudge, to the drive that holds its
// run, and counts the children of a parallel group still at work.
package listening

import (
	"context"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// room is how many settled approvals a listener holds before a hand-off is refused and retried.
const room = 3

// Handed is what the store has settled for a run's drive to write: an expiry when Nudge is empty, otherwise the
// reminder or the escalation it names.
type Handed struct {
	Approval store.Approval
	Nudge    string
}

// Listener is a paused child of a parallel group whose siblings still hold the run's drive. An expiry or a nudge of an
// approval under it is handed to it, so the drive that holds the lock writes it itself.
type Listener struct {
	runID  string
	prefix string
	Handed chan Handed
}

func (l *Listener) holds(approval store.Approval) bool {
	return approval.RunID == l.runID && (approval.Path == l.prefix || strings.HasPrefix(approval.Path, l.prefix+"."))
}

// Board is the listeners of an engine. Its zero value is ready.
type Board struct {
	mu        sync.Mutex
	listeners map[*Listener]struct{}
}

// Listen adds a listener for the approvals of a run at a path and under it.
func (b *Board) Listen(runID, prefix string) *Listener {
	l := &Listener{runID: runID, prefix: prefix, Handed: make(chan Handed, room)}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.listeners == nil {
		b.listeners = map[*Listener]struct{}{}
	}
	b.listeners[l] = struct{}{}
	return l
}

// Unlisten removes a listener.
func (b *Board) Unlisten(l *Listener) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.listeners, l)
}

// HandOff gives what the store settled to the busy drive of its run, and says whether one took it.
func (b *Board) HandOff(h Handed) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for l := range b.listeners {
		if !l.holds(h.Approval) {
			continue
		}
		select {
		case l.Handed <- h:
			return true
		default:
		}
	}
	return false
}

// Siblings counts the children of a parallel group still at work. A child paused for a person no longer counts.
type Siblings struct {
	left  atomic.Int64
	Ended chan struct{}
}

// NewSiblings counts this many children at work.
func NewSiblings(count int) *Siblings {
	s := &Siblings{Ended: make(chan struct{})}
	s.left.Store(int64(count))
	return s
}

// Done counts one child no longer at work; the last closes Ended.
func (s *Siblings) Done() {
	if s.left.Add(-1) == 0 {
		close(s.Ended)
	}
}

// WaitingFor lists the approver slots of an approval that have not answered.
func WaitingFor(approval store.Approval) []any {
	took := []string{}
	for _, answer := range approval.Answers {
		took = append(took, answer.Slot)
	}
	waiting := []any{}
	for _, slot := range approval.Approvers {
		if !slices.Contains(took, slot) {
			waiting = append(waiting, slot)
		}
	}
	return waiting
}

// Await keeps a paused child listening on b while its siblings work. A nudge handed to it is noted and it listens on;
// an expiry gives what expired makes of it. Once the siblings ended or ctx did, it notes what was still handed and
// gives paused, or what expired makes of an expiry among it.
func Await[T any](
	ctx context.Context, b *Board, runID, path string, work *Siblings, note func(Handed), expired func(Handed) T, paused T,
) T {
	l := b.Listen(runID, path)
	work.Done()
	for {
		select {
		case h := <-l.Handed:
			if h.Nudge == "" {
				b.Unlisten(l)
				return expired(h)
			}
			note(h)
			continue
		case <-work.Ended:
		case <-ctx.Done():
		}
		b.Unlisten(l)
		return drained(l, note, expired, paused)
	}
}

// drained notes what was handed to a child as it stopped listening.
func drained[T any](l *Listener, note func(Handed), expired func(Handed) T, paused T) T {
	for {
		select {
		case h := <-l.Handed:
			if h.Nudge == "" {
				return expired(h)
			}
			note(h)
		default:
			return paused
		}
	}
}
