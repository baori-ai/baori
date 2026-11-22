package apply_test

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/apply"
)

// TestTheLiveAgentBoundsEveryTarget checks each kind of target against the live agent's limits.
func TestTheLiveAgentBoundsEveryTarget(t *testing.T) {
	check := apply.LimitCheck{Live: live{limits: apply.Limits{
		Grants: []string{"payments:read"}, Budget: 0.1, Thresholds: map[string]float64{"confidence": 0.8},
	}}}
	cases := map[string]bool{
		"policies":                   false,
		"permission:payments:read":   false,
		"permission:payments:write":  true,
		"budget:0.1":                 false,
		"budget:0.2":                 true,
		"budget:lots":                true,
		"threshold:confidence:0.9":   false,
		"threshold:confidence:0.7":   true,
		"threshold:unknown:0.9":      true,
		"threshold:confidence:a lot": true,
	}
	for target, want := range cases {
		got, err := check.Widens(context.Background(), tenant, learning.Lesson{Agent: agent, Target: target})
		if err != nil || got != want {
			t.Errorf("%s widens %v (%v), want %v", target, got, err, want)
		}
	}
	broken := apply.LimitCheck{Live: live{err: errDown}}
	if _, err := broken.Widens(context.Background(), tenant, learning.Lesson{Target: "budget:0.2"}); err == nil {
		t.Error("an unreadable live agent widened nothing")
	}
}
