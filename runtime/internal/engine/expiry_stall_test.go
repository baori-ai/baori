package engine_test

import (
	"context"
	"runtime"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	spinsFor  = 2_000_000
	busyGroup = `{"id":"group","kind":"parallel","steps":[` + timedAsk + `,{"id":"coolOff","kind":"wait","for":"7d"}]}`
)

// inLiveBubble is inBubble in live mode, where a wait is not shortened, so a parallel sibling holds the run's lock.
func inLiveBubble(t *testing.T, body func(b *bench)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		b.engine.Close()
		b.engine = b.newEngine(engine.ModeLive)
		defer b.engine.Close()
		body(b)
	})
}

// returnsWhileHeld says whether the work ends with time held still. A goroutine waiting on a mutex is not durably
// blocked, so synctest.Wait cannot answer this and would hang: it yields a bounded number of times instead.
func returnsWhileHeld(work func()) bool {
	done := make(chan struct{})
	go func() {
		defer close(done)
		work()
	}()
	for range spinsFor {
		runtime.Gosched()
		select {
		case <-done:
			return true
		default:
		}
	}
	return false
}

func TestASweepDoesNotWaitOnARunWhoseDriveIsBusy(t *testing.T) {
	inLiveBubble(t, func(b *bench) {
		t := b.t
		busy := b.start(planOf(t, busyGroup), nil)
		synctest.Wait()
		quiet := b.start(planOf(t, timedAsk), nil)
		synctest.Wait()
		pass(twoDays)
		swept := returnsWhileHeld(func() {
			if err := b.engine.ExpireDue(); err != nil {
				t.Errorf("sweeping: %v", err)
			}
		})
		if !swept {
			t.Fatal("the sweep waited on the busy run's lock")
		}
		synctest.Wait()
		expect(t, "the quiet run stops", b.status(quiet), store.RunStopped)
		expect(t, "the busy run has no expiry yet", len(named(b.events(busy), events.NameApprovalExpired)), 0)
		pass(5 * twoDays)
		b.engine.Wait()
		b.sweep()
		expect(t, "the busy run stops on a later sweep", b.status(busy), store.RunStopped)
		expect(t, "one expiry", len(named(b.events(busy), events.NameApprovalExpired)), 1)
	})
}

func TestTheWatchStopsOnCancelWhileARunsDriveIsBusy(t *testing.T) {
	inLiveBubble(t, func(b *bench) {
		t := b.t
		b.start(planOf(t, busyGroup), nil)
		synctest.Wait()
		pass(twoDays)
		watching, stop := context.WithCancel(t.Context())
		defer stop()
		stopped := make(chan struct{})
		go func() {
			defer close(stopped)
			b.engine.WatchExpiry(watching)
		}()
		pass(sweepsApart)
		stop()
		if !returnsWhileHeld(func() { <-stopped }) {
			t.Fatal("the watch did not stop while the run's drive was busy, so a shutdown would hang")
		}
	})
}

const sweepsApart = 2 * time.Second
