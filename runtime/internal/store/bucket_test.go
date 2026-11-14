package store_test

import (
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

func TestTD01M75WA8Y1OneBucketRuleSpendsChecksAndRefusesPastItsBurst(t *testing.T) {
	now := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	take := store.Take{ID: "b", Interval: time.Minute, Burst: 2, Now: now, Spend: true}
	full, taken := store.Spent(time.Time{}, false, take)
	if !taken.OK || !full.Equal(now.Add(time.Minute)) {
		t.Fatalf("a new bucket gave %v and %+v", full, taken)
	}
	full, taken = store.Spent(full, true, take)
	if !taken.OK || !full.Equal(now.Add(2*time.Minute)) {
		t.Fatalf("the second token gave %v and %+v", full, taken)
	}
	held, taken := store.Spent(full, true, take)
	if taken.OK || taken.Wait != time.Minute || !held.Equal(full) {
		t.Fatalf("a take past the burst gave %v and %+v, want a wait of a minute", held, taken)
	}
	take.Spend = false
	if same, checked := store.Spent(now.Add(-time.Hour), true, take); !checked.OK || !same.Equal(now) {
		t.Errorf("a check on a full bucket gave %v and %+v, want it passed and nothing spent", same, checked)
	}
}
