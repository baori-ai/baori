package engine_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	waitTen = `{"id":"coolOff","kind":"wait","for":"10m"}`
	// waitThirty is a wait at the default park threshold, which sleeps inside the invocation.
	waitThirty = `{"id":"coolOff","kind":"wait","for":"30s"}`
	waitOne    = `{"id":"coolOff","kind":"wait","for":"1s"}`
	waitFor    = `{"id":"reply","kind":"waitFor","event":"customer-replied","within":"2d","otherwise":{"action":"stop"}}`
	eventNam   = "customer-replied"
	textKey    = "text"
)

// @obligation AC-11
func TestATenMinuteWaitInFakesModeIsShortened(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		begin := time.Now()
		runID := b.runToRest(planOf(t, waitTen, afterStep), nil)
		if got := time.Since(begin); got != 2*time.Second {
			t.Errorf("the wait took %v, want 2s", got)
		}
		found := b.events(runID)
		for _, name := range []string{events.NameWaitStarted, events.NameWaitEnded} {
			matching := named(found, name)
			if len(matching) != 1 || matching[0].Value["shortened"] != true || matching[0].Value["for"] != "10m" {
				t.Errorf("%s: got %+v, want it shortened with for 10m", name, matching)
			}
		}
		output, ok := b.stepResult(runID, "coolOff").Output.(map[string]any)
		if !ok || output["waited"] != "10m" {
			t.Errorf("got %v, want waited 10m", output)
		}
		b.expectValidStream(runID)
	})
}

func TestAWaitAlreadyShorterThanTheLimitIsNotMarkedShortened(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		begin := time.Now()
		runID := b.runToRest(planOf(t, waitOne), nil)
		if got := time.Since(begin); got != time.Second {
			t.Errorf("the wait took %v, want 1s", got)
		}
		if _, marked := named(b.events(runID), events.NameWaitStarted)[0].Value["shortened"]; marked {
			t.Errorf("the wait is marked shortened")
		}
	})
}

func TestAWaitInLiveModeTakesItsFullLength(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		e := b.newEngine(engine.ModeLive)
		defer e.Close()
		begin := time.Now()
		if _, err := e.Start(engine.StartRequest{Plan: planOf(t, waitThirty)}); err != nil {
			t.Fatalf("start: %v", err)
		}
		e.Wait()
		if got := time.Since(begin); got != 30*time.Second {
			t.Errorf("the wait took %v, want 30s", got)
		}
	})
}

func TestAWaitUntilADateSleepsUntilThatDate(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		until := time.Now().Add(time.Second).Format(time.RFC3339)
		runID := b.runToRest(planOf(t, `{"id":"later","kind":"wait","until":"`+until+`"}`), nil)
		if got := b.stepResult(runID, "later").Status; got != events.StatusDone {
			t.Errorf("got %s, want done", got)
		}
		b.expectValidStream(runID)
	})
}

func TestAWaitTheGuardCannotReadFailsTheStep(t *testing.T) {
	cases := []struct {
		name string
		step string
	}{
		{"bad until", `{"id":"later","kind":"wait","until":"soon"}`},
		{"neither for nor until", `{"id":"later","kind":"wait"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				runID := b.runToRest(planOf(b.t, tc.step), nil)
				if got := b.stepResult(runID, "later").Status; got != events.StatusFailed {
					b.t.Errorf("got %s, want failed", got)
				}
			})
		})
	}
}

// @obligation AC-1103
func TestAC1103AWaitCutOffByACleanStopStaysRunningAndResumesAsTheSameRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		e := b.newEngine(engine.ModeLive)
		runID, err := e.Start(engine.StartRequest{Plan: planOf(t, waitThirty)})
		if err != nil {
			t.Fatalf("start: %v", err)
		}
		synctest.Wait()
		e.Close()
		expectLeftRunning(b, runID)
		again := b.newEngine(engine.ModeLive)
		defer again.Close()
		if err := again.ResumeLapsed(); err != nil {
			t.Fatal(err)
		}
		again.Wait()
		expect(t, "status after the next start", b.status(runID), store.RunCompleted)
		expect(t, "run.started", len(typed(b.events(runID), events.TypeRunStarted)), 1)
		expect(t, "run.error", len(typed(b.events(runID), events.TypeRunError)), 0)
		b.expectValidStream(runID)
	})
}

// expectLeftRunning holds that a clean stop left the run running, with no run.finished or run.error written.
func expectLeftRunning(b *bench, runID string) {
	b.t.Helper()
	expect(b.t, "status after the stop", b.status(runID), store.RunRunning)
	found := b.events(runID)
	expect(b.t, "run.finished", len(typed(found, events.TypeRunFinished)), 0)
	expect(b.t, "run.error", len(typed(found, events.TypeRunError)), 0)
}

// @obligation AC-12
func TestADeliveredEventResumesTheRunOnceWithItsPayload(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := b.runToRest(planOf(t, waitFor, afterStep), nil)
		if got := b.status(runID); got != store.RunWaiting {
			t.Fatalf("status: got %s, want waiting", got)
		}
		payload := map[string]any{textKey: "thanks"}
		delivered, err := b.engine.Deliver(engine.Delivery{Event: eventNam, Payload: payload})
		if err != nil || delivered.Taken != 1 {
			t.Fatalf("got %+v, %v, want one delivery", delivered, err)
		}
		b.engine.Wait()
		if got := b.status(runID); got != store.RunCompleted {
			t.Errorf("status: got %s, want completed", got)
		}
		output, ok := b.stepResult(runID, "reply").Output.(map[string]any)
		if !ok || output[textKey] != "thanks" {
			t.Errorf("the step's output: got %v, want the payload", output)
		}
		again, err := b.engine.Deliver(engine.Delivery{Event: eventNam, Payload: payload})
		b.engine.Wait()
		if err != nil || again.Taken != 0 {
			t.Errorf("second delivery: got %+v, %v, want nothing taken", again, err)
		}
		if got := len(b.stub.CallsTo(workertest.EndpointExecute, "after")); got != 1 {
			t.Errorf("the next step ran %d times, want once", got)
		}
		b.expectValidStream(runID)
	})
}

// @obligation AC-12
func TestAnEventThatDoesNotMatchLeavesTheRunWaiting(t *testing.T) {
	withSource := `{"id":"reply","kind":"waitFor","event":"customer-replied","source":"zendesk","within":"2d",` +
		`"payload":{"type":"object","required":["text"]},"otherwise":{"action":"stop"}}`
	cases := []struct {
		name     string
		delivery engine.Delivery
	}{
		{"another name", engine.Delivery{Event: "other", Source: "zendesk"}},
		{"another source", engine.Delivery{Event: eventNam, Source: "stripe"}},
		{"another run", engine.Delivery{Event: eventNam, Source: "zendesk", RunID: "nobody"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				runID := b.runToRest(planOf(b.t, withSource), nil)
				delivered, err := b.engine.Deliver(tc.delivery)
				b.engine.Wait()
				if err != nil || delivered.Taken != 0 {
					b.t.Errorf("got %+v, %v, want nothing taken", delivered, err)
				}
				if got := b.status(runID); got != store.RunWaiting {
					b.t.Errorf("status: got %s, want waiting", got)
				}
			})
		})
	}
}

func TestAPayloadThatBreaksItsSchemaIsRefusedAndTheRunKeepsWaiting(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		step := `{"id":"reply","kind":"waitFor","event":"customer-replied","within":"2d",` +
			`"payload":{"type":"object","required":["text"]},"otherwise":{"action":"stop"}}`
		runID := b.runToRest(planOf(t, step), nil)
		_, err := b.engine.Deliver(engine.Delivery{Event: eventNam, Payload: map[string]any{}})
		if err == nil {
			t.Errorf("got no error, want the payload refused")
		}
		if got := b.status(runID); got != store.RunWaiting {
			t.Errorf("status: got %s, want waiting", got)
		}
	})
}

func TestAResumedRunContinuesTheNumberingOfItsEvents(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := b.runToRest(planOf(t, afterStepNamed("before"), waitFor, afterStep), nil)
		before := len(b.events(runID))
		if _, err := b.engine.Deliver(engine.Delivery{Event: eventNam}); err != nil {
			t.Fatalf("deliver: %v", err)
		}
		b.engine.Wait()
		if got := len(b.events(runID)); got <= before {
			t.Errorf("got %d events, want more than %d", got, before)
		}
		if got := len(b.stub.CallsTo(workertest.EndpointExecute, "before")); got != 1 {
			t.Errorf("the finished step ran %d times, want once", got)
		}
		b.expectValidStream(runID)
	})
}

func TestDeliveringToARunThatDoesNotLoadIsReported(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		if err := b.store.CreateRun(store.Run{ID: "bad", Status: store.RunWaiting, Plan: []byte(`{`)}); err != nil {
			t.Fatalf("create: %v", err)
		}
		if _, err := b.engine.Deliver(engine.Delivery{Event: eventNam}); err == nil {
			t.Errorf("got no error, want the load's")
		}
	})
}
