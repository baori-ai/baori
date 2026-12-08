package engine_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

func runRefundToApproval(b *bench, total float64) string {
	b.t.Helper()
	scriptRefund(b, total)
	runID := b.runToRest(refundPlan(b.t), refundTicket())
	expect(b.t, "status at the approval", b.status(runID), store.RunWaiting)
	return runID
}

// @obligation AC-2
func TestTheRefundPlanRunsInTheOrderOfTheExampleStream(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := runRefundToApproval(b, 140)
		b.answer(pendingApproval(b).ID, approveWith(map[string]any{amountKey: 120.0}))
		got := groupOrderFree(startedPaths(b.events(runID)))
		want := groupOrderFree(withKeptLines(exampleStartedPaths(t)))
		if !slices.Equal(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})
}

// @obligation AC-5 AC-14
func TestTheRefundIsApprovedWithAChangeAndFinishesWithIt(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := runRefundToApproval(b, 140)
		found := b.events(runID)
		requested := named(found, events.NameApprovalRequested)
		if len(requested) != 1 {
			t.Fatalf("got %d approval.requested, want 1", len(requested))
		}
		var binds events.StepRef
		decodeRaw(t, []byte(asText(t, requested[0].Value["binds"])), &binds)
		if binds.Path != refundPath {
			t.Errorf("binds: got %+v, want refund", binds)
		}
		b.answer(pendingApproval(b).ID, approveWith(map[string]any{amountKey: 120.0}))
		expect(t, "status", b.status(runID), store.RunCompleted)
		calls := b.stub.CallsTo(workertest.EndpointExecute, refundPath)
		if len(calls) != 1 || !strings.Contains(string(calls[0].Raw), `"amount":120`) {
			t.Errorf("got %+v, want amount 120 sent", calls)
		}
		found = b.events(runID)
		expect(t, "skipped approvals", len(named(found, events.NameApprovalSkipped)), 1)
		last := lastEvent(t, found)
		expect(t, "outcome", last.Outcome, events.OutcomeCompleted)
		expect(t, "run cost", last.Cost.Money.Amount, 0.0035)
		expect(t, "run tokens", last.Cost.TokensIn, 1130)
		result, _ := last.Result.(map[string]any)
		expect(t, "the result's amount", result[amountKey], any(120.0))
		b.expectValidStream(runID)
	})
}

// @obligation AC-16
func TestAResumedRunMakesNoSecondCallForFinishedSteps(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := runRefundToApproval(b, 140)
		before := len(b.stub.Calls())
		seq := len(b.events(runID))
		fresh := b.newEngine(engine.ModeFakes)
		defer fresh.Close()
		if _, err := fresh.Answer(pendingApproval(b).ID, approveWith(map[string]any{amountKey: 120.0})); err != nil {
			t.Fatalf("answering on the fresh engine: %v", err)
		}
		fresh.Wait()
		expect(t, "status", b.status(runID), store.RunCompleted)
		finished := []string{topicRead, "unlessType", "lookups.order", "lookups.customer", "fraud", "fraud.history"}
		for _, call := range b.stub.Calls()[before:] {
			if slices.Contains(finished, call.Path) {
				t.Errorf("a finished step was called again: %+v", call)
			}
		}
		found := b.events(runID)
		if found[seq].Seq != seq+1 {
			t.Errorf("numbering after the resume: got %d, want %d", found[seq].Seq, seq+1)
		}
		b.expectValidStream(runID)
	})
}

// @obligation AC-34
func TestAnAmountBelowZeroIsRefusedAndTheWriteIsNotSent(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := runRefundToApproval(b, 140)
		_, err := b.engine.Answer(pendingApproval(b).ID, approveWith(map[string]any{amountKey: -5000.0}))
		b.engine.Wait()
		if !errors.Is(err, store.ErrRaised) {
			t.Errorf("got %v, want it refused", err)
		}
		expect(t, "answers recorded", len(pendingApproval(b).Answers), 0)
		expect(t, "status", b.status(runID), store.RunWaiting)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
	})
}

// @obligation AC-25
func TestAnAnswerRaisingTheAmountIsRefusedAndLeavesTheSlotOpen(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := runRefundToApproval(b, 140)
		id := pendingApproval(b).ID
		_, err := b.engine.Answer(id, approveWith(map[string]any{amountKey: 1200.0}))
		b.engine.Wait()
		if !errors.Is(err, store.ErrRaised) {
			t.Errorf("got %v, want ErrRaised", err)
		}
		expect(t, "answers recorded", len(pendingApproval(b).Answers), 0)
		expect(t, "status", b.status(runID), store.RunWaiting)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
		expect(t, "approval.answered events", len(named(b.events(runID), events.NameApprovalAnswered)), 0)
		b.answer(id, approveWith(map[string]any{amountKey: 120.0}))
		expect(t, "final status", b.status(runID), store.RunCompleted)
		calls := b.stub.CallsTo(workertest.EndpointExecute, refundPath)
		if len(calls) != 1 || !strings.Contains(string(calls[0].Raw), `"amount":120`) {
			t.Errorf("got %+v, want amount 120 sent", calls)
		}
	})
}

func TestAnOrderOverTheLimitBringsTheSecondApprovalIn(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := runRefundToApproval(b, 1200)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(t, "status at the second approval", b.status(runID), store.RunWaiting)
		second := pendingApproval(b)
		expect(t, "second approval", second.Path, "fourEyes")
		for _, name := range []string{"lead", "finance"} {
			b.answer(second.ID, store.Answer{By: name, Decision: store.ApprovalApproved})
		}
		expect(t, "final status", b.status(runID), store.RunCompleted)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
		b.expectValidStream(runID)
	})
}

func TestTheCustomerLookupFailingLeavesARefundThatStillDrafts(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		scriptRefund(b, 140)
		b.stub.On("lookups.customer", workertest.Script{
			Map:     mapTo(map[string]any{customerKey: customerID}),
			Execute: alwaysFails().Execute,
		})
		runID := b.runToRest(refundPlan(t), refundTicket())
		expect(t, "status", b.status(runID), store.RunWaiting)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(t, "status at the second approval", b.status(runID), store.RunWaiting)
		answerFourEyes(b)
		expect(t, "final status", b.status(runID), store.RunCompleted)
		expect(t, "reply drafts", len(b.stub.CallsTo(workertest.EndpointFake, "reply")), 1)
		b.expectValidStream(runID)
	})
}

// @obligation AC-23
func TestTheWorkerAndTheEventsNeverSeeASecretValue(t *testing.T) {
	const fakeValue = "fake-key-do-not-leak"
	t.Setenv("PAYMENTS_KEY", fakeValue)
	inBubble(t, func(b *bench) {
		runID := runRefundToApproval(b, 140)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		for _, call := range b.stub.Calls() {
			if strings.Contains(string(call.Raw), fakeValue) {
				b.t.Errorf("the worker received the secret: %s", call.Raw)
			}
		}
		for _, event := range b.events(runID) {
			if strings.Contains(asText(b.t, event), fakeValue) {
				b.t.Errorf("an event carries the secret: %+v", event)
			}
		}
	})
}

// @obligation AC-30
func TestLoweringTheAmountDoesNotDropTheSecondApprovalOfALargeOrder(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		var fourEyes *plan.Step
		plan.Walk(refundPlan(t), func(path string, s *plan.Step) {
			if path == "fourEyes" {
				fourEyes = s
			}
		})
		if fourEyes == nil || !slices.Equal(fourEyes.Condition.Reads, []string{orderTotalRead}) {
			t.Fatalf("got %+v, want the contract plan's fourEyes to read order.total", fourEyes)
		}
		runID := runRefundToApproval(b, 1200)
		b.answer(pendingApproval(b).ID, approveWith(map[string]any{amountKey: 120.0}))
		expect(t, "status at the second approval", b.status(runID), store.RunWaiting)
		expect(t, "second approval", pendingApproval(b).Path, "fourEyes")
	})
}

// fraudOnTheTicket answers the fraud line the way the compiled plan wires it: the customer id from the ticket and the
// total from the order, so nothing here depends on the customer lookup.
func fraudOnTheTicket() workertest.Script {
	return workertest.Script{
		Map: func(req wire.MapRequest) (wire.MapResponse, error) {
			ticket, _ := req.Context["input"].(map[string]any)
			input := map[string]any{customerKey: ticket[customerKey], totalKey: numberAt(req.Context, "order", totalKey)}
			return wire.MapResponse{Input: input, Reads: []string{"input.customerId", orderTotalRead}}, nil
		},
		Output: func(wire.OutputRequest) (wire.OutputResponse, error) {
			return wire.OutputResponse{Output: cleanVerdict()}, nil
		},
	}
}

func startedStep(t *testing.T, found []events.Event, path string) events.Event {
	t.Helper()
	for _, event := range found {
		if event.Type == events.TypeStepStarted && event.StepName == path {
			return event
		}
	}
	t.Fatalf("no STEP_STARTED for %s", path)
	return events.Event{}
}

// expectFraudOnTheTicket checks the fraud line saw no customer, and took the ticket's customer id and the order total.
func expectFraudOnTheTicket(b *bench, runID string) {
	b.t.Helper()
	calls := b.stub.CallsTo(workertest.EndpointMap, "fraud")
	if len(calls) != 1 {
		b.t.Fatalf("got %d maps of the fraud line, want 1", len(calls))
	}
	var req wire.MapRequest
	decodeRaw(b.t, calls[0].Raw, &req)
	expect(b.t, "customer in the context", req.Context["customer"], any(nil))
	fraud := startedStep(b.t, b.events(runID), "fraud")
	hidden := memorytest.Digest(b.t, []byte(benchKey), "customer", customerID)
	expect(b.t, "input", asText(b.t, fraud.Input), asText(b.t, map[string]any{customerKey: hidden, totalKey: 140.0}))
}

func TestARefundWhoseCustomerLookupFailsChecksFraudOnTheTicketsCustomerID(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		scriptRefund(b, 140)
		b.stub.On("lookups.customer", alwaysFails())
		b.stub.On("fraud", fraudOnTheTicket())
		runID := b.runToRest(refundPlan(t), refundTicket())
		b.answer(pendingApproval(b).ID, approveWith(map[string]any{amountKey: 120.0}))
		answerFourEyes(b)
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "approvals asked", len(named(b.events(runID), events.NameApprovalRequested)), 2)
		expectFraudOnTheTicket(b, runID)
		b.expectValidStream(runID)
	})
}

func TestARefundWhoseCustomerLookupFindsNothingChecksFraudOnTheTicketsCustomerID(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		scriptRefund(b, 140)
		b.stub.On("lookups.customer", workertest.Script{
			Map:     mapTo(map[string]any{customerKey: customerID}, "input.customerId"),
			Execute: outputs(nil).Execute,
		})
		b.stub.On("fraud", fraudOnTheTicket())
		runID := b.runToRest(refundPlan(t), refundTicket())
		b.answer(pendingApproval(b).ID, approveWith(map[string]any{amountKey: 120.0}))
		expect(t, "status", b.status(runID), store.RunCompleted)
		found := b.events(runID)
		expect(t, "approvals asked", len(named(found, events.NameApprovalRequested)), 1)
		expect(t, "approvals skipped", len(named(found, events.NameApprovalSkipped)), 1)
		expectFraudOnTheTicket(b, runID)
		b.expectValidStream(runID)
	})
}
