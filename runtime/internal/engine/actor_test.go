package engine_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const keyActor = `"actor":{"kind":"api-key","name":"support-desk"}`

func (b *bench) startAs(steps []string, actor events.Actor) string {
	b.t.Helper()
	runID, err := b.engine.Start(engine.StartRequest{Plan: planOf(b.t, steps...), Actor: actor, Entry: "http"})
	if err != nil {
		b.t.Fatalf("starting the run: %v", err)
	}
	b.engine.Wait()
	return runID
}

func executeRaw(b *bench, path string) string {
	b.t.Helper()
	calls := b.stub.CallsTo(workertest.EndpointExecute, path)
	if len(calls) == 0 {
		b.t.Fatalf("no execute call reached %s", path)
	}
	return string(calls[0].Raw)
}

func TestAC7TheActorReachesTheContextAtTheTopInASubAgentAndAfterAResume(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		sub := subOpen + codeA + `]}}`
		actor := events.Actor{Kind: events.ActorKey, Name: "support-desk"}
		runID := b.startAs([]string{sub, plainAsk, afterStep}, actor)
		if raw := executeRaw(b, "sub.first"); !strings.Contains(raw, keyActor) {
			t.Errorf("got %s, want the actor in the sub-agent's context", raw)
		}
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(t, "status", b.status(runID), store.RunCompleted)
		if raw := executeRaw(b, "after"); !strings.Contains(raw, keyActor) {
			t.Errorf("got %s, want the actor in the context after the resume", raw)
		}
	})
}

func TestAC8TheActorAndTheEntryAreRecordedOnTheRunAndItsFirstEvent(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		actor := events.Actor{Kind: events.ActorSystem, Name: "schedule:demo"}
		runID := b.startAs([]string{codeA}, actor)
		run, _, err := b.store.LoadRun(runID)
		if err != nil {
			t.Fatalf("reading the run: %v", err)
		}
		expect(t, "run actor", run.Actor, actor)
		first := b.events(runID)[0]
		expect(t, "event actor", *first.Actor, actor)
		expect(t, "event entry", first.Entry, "http")
		b.expectValidStream(runID)
	})
}

func TestAC57TheExecuteRequestCarriesTheRunPersonAndNoToken(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.startAs([]string{codeA}, events.Actor{Kind: events.ActorKey, Name: "ann"})
		raw := executeRaw(b, "first")
		if !strings.Contains(raw, `"person":"ann"`) || strings.Contains(raw, "token") {
			b.t.Errorf("AC-57 got %s, want the run person and no token", raw)
		}
	})
}

func TestAnEmptyActorIsRecordedAsNoKey(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := b.runToRest(planOf(t, codeA), nil)
		expect(t, "event actor", *b.events(runID)[0].Actor, events.Actor{Kind: events.ActorNone})
		if raw := executeRaw(b, "first"); !strings.Contains(raw, `"actor":{"kind":"none"}`) {
			t.Errorf("got %s, want actor none in the context", raw)
		}
	})
}
