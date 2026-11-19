package stepplan_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
)

// FR-18: each parked step has one id made of its run, path and attempt, distinct across attempts and runs.
func TestFR18EachParkedStepHasOneIdOfRunPathAndAttempt(t *testing.T) {
	ids := map[string]bool{}
	for _, id := range []string{
		stepplan.ParkedID("run_1", "verify", 1), stepplan.ParkedID("run_1", "verify", 2),
		stepplan.ParkedID("run_2", "verify", 1), stepplan.ParkedID("run_1", "check", 1),
	} {
		ids[id] = true
	}
	if len(ids) != 4 || stepplan.ParkedID("run_1", "verify", 1) != "run_1/verify/1" {
		t.Fatalf("the parked ids are %v", ids)
	}
}
