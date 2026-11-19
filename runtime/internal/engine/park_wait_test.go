package engine_test

import (
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func waitOf(length string) string {
	return `{"id":"coolOff","kind":"wait","for":"` + length + `"}`
}

func TestAC63WaitsOf29And30SecondsStayInTheInvocationAnd31Parks(t *testing.T) {
	for length, parks := range map[string]bool{"29s": false, "30s": false, "31s": true} {
		inBubble(t, func(b *bench) {
			t := b.t
			e := b.newEngine(engine.ModeLive)
			defer e.Close()
			runID, err := e.Start(engine.StartRequest{Plan: planOf(t, waitOf(length), afterStep)})
			if err != nil {
				t.Fatal(err)
			}
			e.Wait()
			want := store.RunCompleted
			if parks {
				want = store.RunWaiting
			}
			expect(t, "status after a wait of "+length, b.status(runID), want)
		})
	}
}

func TestAC67AParkedWaitResumesFromAWakeWithNoProcessRunningInBetween(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		first := b.newEngine(engine.ModeLive)
		runID, err := first.Start(engine.StartRequest{Plan: planOf(t, waitOf("10m"), afterStep)})
		if err != nil {
			t.Fatal(err)
		}
		first.Wait()
		expect(t, "status once parked", b.status(runID), store.RunWaiting)
		expect(t, "a deadline wake is kept on the run", b.run(runID).Deadline.IsZero(), false)
		first.Close()
		pass(10*time.Minute + slowtool.Grace + time.Second)
		fresh := b.newEngine(engine.ModeLive)
		defer fresh.Close()
		expireNow(t, fresh)
		fresh.Wait()
		expect(t, "status after the wake", b.status(runID), store.RunCompleted)
		expect(t, "the wait shows its length", b.stepResult(runID, "coolOff").Output.(map[string]any)["waited"], "10m")
	})
}
