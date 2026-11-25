package dataapi

import (
	"context"
	"errors"
	"testing"
	"time"
)

// waitedUntilGivingUp runs one statement on a cluster that never stops resuming and gives the total wait.
func waitedUntilGivingUp(t *testing.T, budget time.Duration) time.Duration {
	t.Helper()
	db, clock := openFakeWith(t, &fakeAPI{realLeft: 1000, realType: realAWSResumingType}, budget)
	if _, err := db.ExecContext(context.Background(), `INSERT INTO runs (id) VALUES ($1)`, "r1"); !errors.Is(
		err, ErrResuming) {
		t.Fatalf("a cluster resuming past the budget gave %v, not ErrResuming", err)
	}
	var waited time.Duration
	for _, wait := range clock.slept {
		waited += wait
	}
	return waited
}

// @obligation AC-55
// Covers AC-55
func TestAC55AStoreWithNoResumeBudgetRetriesUntil60SecondsAndGivesUpAfter(t *testing.T) {
	waited := waitedUntilGivingUp(t, 0)
	if DefaultResumeBudget != 60*time.Second || waited < 60*time.Second || waited >= 60*time.Second+resumeCeiling {
		t.Fatalf("the default budget %v gave up after %v of waiting", DefaultResumeBudget, waited)
	}
}

// @obligation AC-56
// Covers AC-56
func TestAC56AConfiguredResumeBudgetIsHonouredOnTheClock(t *testing.T) {
	for _, budget := range []time.Duration{20 * time.Second, 90 * time.Second} {
		if waited := waitedUntilGivingUp(t, budget); waited < budget || waited >= budget+resumeCeiling {
			t.Fatalf("a %v budget gave up after %v of waiting", budget, waited)
		}
	}
}
