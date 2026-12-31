package builder

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
)

// joins asks the gate for each source in turn as a new build and wants it let in, or refused with builder-busy.
func joins(t *testing.T, g *gate, in bool, sources ...string) {
	t.Helper()
	for _, source := range sources {
		_, owner, err := g.join(source)
		if in && (err != nil || !owner) {
			t.Fatalf("build %s was not let in: owner %t, %v", source, owner, err)
		}
		if !in && !codeIs(err, CodeBusy) {
			t.Fatalf("build %s past the last place got %v, want builder-busy", source, err)
		}
	}
}

// @obligation AC-58
// TestGateCountsABuildOnce proves a build that took its slot no longer fills the queue, so the next build with
// room is let in, and builds that have not reached their slots yet already fill it, so one too many is refused.
func TestGateCountsABuildOnce(t *testing.T) {
	t.Run("the slots are taken and the queue is empty", func(t *testing.T) {
		g := newGate(2, 1)
		joins(t, g, true, "a", "b")
		for range 2 {
			if _, err := g.take(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		joins(t, g, true, "c")
		joins(t, g, false, "d")
	})
	t.Run("no build has reached its slot yet", func(t *testing.T) {
		g := newGate(2, 1)
		joins(t, g, true, "a", "b", "c")
		joins(t, g, false, "d")
	})
}

// burst counts what one round of requests at once did: how many ran, the most at one time, and how many were refused.
type burst struct {
	mu                     sync.Mutex
	running, most, refused int
}

// run holds the slot a request got until hold closes, then frees it. A request that got none counts as refused.
func (b *burst) run(g *gate, err error, hold <-chan struct{}) {
	b.mu.Lock()
	if err != nil {
		b.refused++
		b.mu.Unlock()
		return
	}
	b.running++
	b.most = max(b.most, b.running)
	b.mu.Unlock()
	<-hold
	b.mu.Lock()
	b.running--
	b.mu.Unlock()
	g.release()
}

// built asks for a slot as a new build of source does, and gives it to run.
func (b *burst) built(ctx context.Context, g *gate, source string, hold <-chan struct{}) {
	made, _, err := g.join(source)
	if err == nil {
		defer g.finish(source, made)
		_, err = g.take(ctx)
	}
	b.run(g, err, hold)
}

// @obligation AC-58
// TestBurstFillsEveryPlace proves of a burst of builds and verifies asking at once exactly slots plus queue are let
// in and never more than slots run at once, round after round on one gate.
func TestBurstFillsEveryPlace(t *testing.T) {
	const slots, queue, over = 2, 8, 3
	synctest.Test(t, func(t *testing.T) {
		g := newGate(slots, queue)
		for round := range 200 {
			var seen burst
			var wg sync.WaitGroup
			hold := make(chan struct{})
			for i := range slots + queue + over {
				if i%2 == 0 {
					wg.Go(func() { seen.run(g, g.queued(t.Context()), hold) })
				} else {
					wg.Go(func() { seen.built(t.Context(), g, strconv.Itoa(i), hold) })
				}
			}
			synctest.Wait()
			close(hold)
			wg.Wait()
			if seen.refused != over || seen.most != slots {
				t.Fatalf("round %d refused %d and ran %d at once, want %d and %d", round, seen.refused, seen.most, over,
					slots)
			}
		}
	})
}

// @obligation AC-58
// TestEveryWayOutGivesItsPlaceBackOnce proves a build that ends, fails or runs out of time, with a request that
// joined it, and a verify cancelled while it waits, each leave the gate with every place free and none too many.
func TestEveryWayOutGivesItsPlaceBackOnce(t *testing.T) {
	for name, one := range map[string]struct {
		does outcome
		code string
	}{
		"built":       {okOutcome(), ""},
		"failed":      {outcome{exit: 2}, CodeFailed},
		"out of time": {outcome{hang: true}, CodeTimeout},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { waysOut(t, one.does, one.code) })
		})
	}
}

// askers is how many requests waysOut makes for one build: the one that starts it and the one that joins it.
const askers = 2

// waysOut runs a build that ends as does says, on a gate with one slot and one place in the queue, with a request
// that joins it and one cancelled while it waits, and wants the build to end with code and both places free after.
func waysOut(t *testing.T, does outcome, code string) {
	t.Helper()
	docker := newStandin(RuntimeGVisor)
	docker.behave = func(name string, _ []string) outcome {
		if strings.HasSuffix(name, "-proxy") || strings.HasSuffix(name, "-probe") {
			return okOutcome()
		}
		return does
	}
	hold := make(chan struct{})
	if !does.hang {
		does.hold = hold
	}
	b := fixture(t, docker, "a")
	b.gate = newGate(1, 1)
	ends := make(chan error, askers)
	for range askers {
		go func() {
			_, err := b.Build(t.Context(), release("a"), digestOf("a"))
			ends <- err
		}()
	}
	synctest.Wait()
	cancelledWait(t, b.gate)
	close(hold)
	for range askers {
		if err := <-ends; (err != nil || code != "") && !codeIs(err, code) {
			t.Fatalf("the build got %v, want the code %q", err, code)
		}
	}
	synctest.Wait()
	joins(t, b.gate, true, "first", "second")
	joins(t, b.gate, false, "third")
}

// cancelledWait takes the last place of g as a verify that waits, wants g full then, and cancels the wait.
func cancelledWait(t *testing.T, g *gate) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	waits := make(chan error, 1)
	go func() { waits <- g.queued(ctx) }()
	synctest.Wait()
	joins(t, g, false, "over")
	cancel()
	if err := <-waits; !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancelled wait got %v", err)
	}
}
