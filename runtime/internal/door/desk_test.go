package door_test

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

// downDesk is a front desk that cannot be reached.
type downDesk struct{}

func (downDesk) Put(context.Context, frontdesk.Put) (frontdesk.Outcome, error) {
	return "", frontdesk.ErrUnreachable
}

func (downDesk) Get(context.Context, frontdesk.Key) (frontdesk.Item, bool, error) {
	return frontdesk.Item{}, false, frontdesk.ErrUnreachable
}
func (downDesk) Delete(context.Context, frontdesk.Key) error { return frontdesk.ErrUnreachable }
func (downDesk) Swap(context.Context, frontdesk.Key, frontdesk.Match, *frontdesk.Item) (bool, error) {
	return false, frontdesk.ErrUnreachable
}

func (downDesk) Increment(context.Context, frontdesk.Key, int64, time.Time) (int64, error) {
	return 0, frontdesk.ErrUnreachable
}

// runDatabase counts every repeat and limit read that reaches the run database.
type runDatabase struct {
	*memory.Store
	reads atomic.Int64
}

func (r *runDatabase) ClaimRepeat(claim store.Repeat, now time.Time) (store.Repeat, bool, error) {
	r.reads.Add(1)
	return r.Store.ClaimRepeat(claim, now)
}

func (r *runDatabase) TakeToken(take store.Take) (store.Taken, error) {
	r.reads.Add(1)
	return r.Store.TakeToken(take)
}

// AC-12 FR-13 FR-14: with the front desk unreachable, a delivery and a limited call get a retry-later 503, nothing
// starts, nothing is let through, and the run database is not read for the limit or the repeat key.
func TestAC12AnUnreachableDeskAnswersRetryLaterAndNeverWakesTheRunDatabase(t *testing.T) {
	runs := &runDatabase{Store: memory.New()}
	held := (&frontdesk.Cards{Desk: downDesk{}, Now: time.Now}).Wrap(runs)
	var started atomic.Int64
	_, err := door.NewRepeats(held).Once(repeatKey("k-1", "{}"), counting(&started))
	status, _, refused := door.RepeatRefused(err, "/refunds")
	if !errors.Is(err, door.ErrStoreDown) || status != http.StatusServiceUnavailable || !refused || started.Load() != 0 {
		t.Fatalf("a delivery gave %v and %d with %d runs, want 503 and nothing started", err, status, started.Load())
	}
	if ok, _ := door.NewStoredLimiter(held).Allow("key:desk", refundRoute(), moment()); ok {
		t.Fatal("a limited call was let through")
	}
	if runs.reads.Load() != 0 {
		t.Fatalf("the run database was read %d times for the limit and the repeat key", runs.reads.Load())
	}
}
