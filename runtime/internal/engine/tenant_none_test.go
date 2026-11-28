package engine_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
)

// @obligation AC-4
// TestAC4StartSetsNoTenant pins ruling D-01M79TFMS7V8VXYM0XF2C45CT0 (TD-01M79Y6NJK5M523DE6V056XK9V): a run the engine
// starts carries no tenant. If Start ever sets one, this test fails, so the day runs carry a tenant is a decision.
func TestAC4StartSetsNoTenant(t *testing.T) {
	inBubble(t, func(b *bench) {
		e, _ := controlled(b)
		runID, err := e.Start(engine.StartRequest{Plan: planOf(b.t, firstTool)})
		if err != nil {
			t.Fatal(err)
		}
		e.Wait()
		run, _, err := b.store.LoadRun(runID)
		if err != nil {
			t.Fatalf("loading the run: %v", err)
		}
		if run.Tenant != "" {
			t.Fatalf("Start set the tenant %q on a run; runs carry no tenant until the owner rules otherwise", run.Tenant)
		}
	})
}
