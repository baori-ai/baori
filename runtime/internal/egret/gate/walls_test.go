package gate

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
)

// productionBudget is production's response-time budget for admitting a run while a test environment is over its
// quota and every one of its slots is busy (the builder's threshold, FR-48).
const productionBudget = 50 * time.Millisecond

func wallsPolicy() contract.TrustPolicy {
	ceiling := int64(5)
	return contract.TrustPolicy{
		Environments: map[string]contract.TrustPolicyEnvironmentsValue{
			"feature-x": {Rules: rulesTest, MaxRunsPerDay: 3},
			"staging":   {Rules: rulesTest, MaxRunsPerDay: 50},
		},
		Limits: &contract.TrustPolicyLimits{MaxEnvironments: 3, MaxRunsPerDay: &ceiling},
	}
}

// @obligation AC-68 PI-14
// TestAC68ATestEnvironmentOverItsQuotaLeavesProductionWithinBudget runs a test environment past its quota and fills
// its slots from many goroutines: it is refused at once with its own code, and production admits each run within its
// response-time budget.
func TestAC68ATestEnvironmentOverItsQuotaLeavesProductionWithinBudget(t *testing.T) {
	now := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	walls := &Walls{Now: func() time.Time { return now }, InFlight: 2}
	policy := wallsPolicy()
	for range 2 {
		if _, err := walls.Enter(policy, "feature-x"); err != nil {
			t.Fatal(err)
		}
	}
	var wall WallError
	if _, err := walls.Enter(policy, "feature-x"); !errors.As(err, &wall) || wall.Code != CodeEnvironmentBusy {
		t.Fatalf("a third run at once gave %v, want environment-busy", err)
	}
	var group sync.WaitGroup
	for range 64 {
		group.Go(func() {
			for range 100 {
				_, _ = walls.Enter(policy, "feature-x")
			}
		})
	}
	for range 20 {
		began := time.Now()
		leave, err := walls.Enter(policy, Production)
		if took := time.Since(began); err != nil || took > productionBudget {
			t.Fatalf("production took %v (%v) beside a runaway test environment, budget %v", took, err, productionBudget)
		}
		leave()
	}
	group.Wait()
}

// @obligation AC-68 PI-14
// TestAC68EachEnvironmentHasItsOwnDailyQuota: feature-x stops at its own 3 runs, staging at the plan ceiling of 5,
// and a new UTC day starts each count again. A run that ends frees its slot once.
func TestAC68EachEnvironmentHasItsOwnDailyQuota(t *testing.T) {
	now := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	walls := &Walls{Now: func() time.Time { return now }}
	policy := wallsPolicy()
	for environment, quota := range map[string]int{"feature-x": 3, "staging": 5} {
		for range quota {
			leave, err := walls.Enter(policy, environment)
			if err != nil {
				t.Fatalf("%s refused a run within its quota: %v", environment, err)
			}
			leave()
			leave()
		}
		_, err := walls.Enter(policy, environment)
		var wall WallError
		if !errors.As(err, &wall) || wall.Code != CodeEnvironmentOverQuota || !strings.Contains(err.Error(), environment) {
			t.Fatalf("%s over its quota gave %v", environment, err)
		}
	}
	now = now.Add(24 * time.Hour)
	if _, err := walls.Enter(policy, "feature-x"); err != nil {
		t.Fatalf("a new day still refused: %v", err)
	}
}
