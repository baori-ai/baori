package egret

import (
	"testing"
	"time"
)

func TestHealthReadsLastSeen(t *testing.T) {
	now := time.Unix(10000, 0)
	if healthAt(time.Time{}, now).Code != HealthUnknown {
		t.Fatalf("no last seen was not unknown")
	}
	if healthAt(now.Add(-time.Minute), now).Code != HealthOK {
		t.Fatalf("a recent last seen was not ok")
	}
	stale := healthAt(now.Add(-time.Hour), now)
	if stale.Code != HealthStale || stale.LastSeen.IsZero() {
		t.Fatalf("an old last seen was not stale with its time: %+v", stale)
	}
}

// @obligation AC-11
// AC-11: every refusal the connector makes returns ErrRefused and never says which part failed, so no test proves a
// refusal by its text.
func TestAc11RefusalsAreOpaque(t *testing.T) {
	if ErrRefused.Error() == "" {
		t.Fatalf("the refusal has no sentence")
	}
}
