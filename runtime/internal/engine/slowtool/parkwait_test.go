package slowtool_test

import (
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

func TestFR64AParkedWaitWaitsOnItsEndAndEndsDoneWhenItPasses(t *testing.T) {
	end := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	parked := slowtool.ParkWait("run_1", "coolOff", end, "10m")
	deadline, waits := slowtool.DeadlineOf(parked)
	if parked.Status != events.StatusWaiting || !waits || deadline.Before(end) {
		t.Fatalf("parked %+v, deadline %v %v", parked, deadline, waits)
	}
	done := slowtool.Expire(&plan.Step{Kind: plan.KindWait}, parked)
	if done.Status != events.StatusDone || done.Awaiting != "" || done.Output.(map[string]any)["waited"] != "10m" {
		t.Errorf("a passed wait ended %+v", done)
	}
}
