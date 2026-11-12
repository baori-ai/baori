package engine_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	twoDays  = 48 * time.Hour
	timedAsk = `{"id":"approval","kind":"approval","approvers":["` + leadSlot + `"],"via":{"email":true},` +
		`"within":"2d"}`
	timedAlertAsk = `{"id":"approval","kind":"approval","approvers":["` + leadSlot + `"],"via":{"email":true},` +
		`"within":"2d",` +
		`"otherwise":{"action":"alert","via":{"slack":"#s"},"reason":"too slow"}}`
	boundAsk    = `{"id":"approval","kind":"approval","approvers":["` + leadSlot + `"],"within":"2d","binds":"refund"}`
	timedTwoAsk = `{"id":"approval","kind":"approval","approvers":["` + leadSlot + `","finance"],"count":2,` +
		`"via":{"email":true},"within":"1h"}`
	leadSlot  = "lead"
	askID     = "approval"
	lateWords = "the time to answer ran out at "
)

// pass moves the fake clock of the bubble on.
func pass(d time.Duration) {
	<-time.After(d)
}

func (b *bench) sweep() {
	b.t.Helper()
	if err := b.engine.ExpireDue(); err != nil {
		b.t.Fatalf("sweeping: %v", err)
	}
	b.engine.Wait()
}

func TestAnAnswerBeforeTheDeadlineCounts(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID := b.runToRest(planOf(b.t, timedAsk), nil)
		pass(twoDays - time.Second)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(b.t, "status", b.status(runID), store.RunCompleted)
	})
}

func TestAnAnswerAtOrAfterTheDeadlineIsRefusedAndStopsTheRun(t *testing.T) {
	for _, late := range []time.Duration{0, time.Minute} {
		t.Run(late.String(), func(t *testing.T) {
			inBubble(t, func(b *bench) {
				runID := b.runToRest(planOf(b.t, timedAsk), nil)
				id := pendingApproval(b).ID
				pass(twoDays + late)
				_, err := b.engine.Answer(id, approveWith(nil))
				if !errors.Is(err, store.ErrApprovalExpired) {
					b.t.Fatalf("got %v, want ErrApprovalExpired", err)
				}
				b.engine.Wait()
				expect(b.t, "status", b.status(runID), store.RunStopped)
			})
		})
	}
}

func TestEveryLateAnswerGetsTheOneSentence(t *testing.T) {
	answers := []store.Answer{
		{By: "a", Decision: store.ApprovalApproved, Revision: 1},
		{By: "a", Decision: store.ApprovalDeclined, Revision: 1},
		{By: "a", Decision: store.ApprovalApproved, Revision: 1},
		{By: "a", Decision: store.ApprovalApproved, Revision: 99},
		{By: "a", Decision: store.ApprovalApproved, Revision: 1, Change: map[string]any{"nope": 9.0}},
	}
	inBubble(t, func(b *bench) {
		b.runToRest(planOf(b.t, timedAsk), nil)
		id := pendingApproval(b).ID
		pass(twoDays)
		want := "approval " + id + ": " + lateWords + "2000-01-03T00:00:00Z, and the run stopped"
		for _, answer := range answers {
			_, err := b.engine.Answer(id, answer)
			if err == nil || err.Error() != want {
				b.t.Errorf("got %v, want %q", err, want)
			}
			b.engine.Wait()
		}
	})
}

func TestAnUnansweredApprovalStopsWithItsReasonAndSendsNothing(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := b.runToRest(planOf(t, timedAsk, loneWrite), nil)
		pass(twoDays)
		b.sweep()
		expect(t, "status", b.status(runID), store.RunStopped)
		found := b.events(runID)
		last := lastEvent(t, found)
		expect(t, "outcome", last.Outcome, events.OutcomeStopped)
		expect(t, "stopped by", last.StoppedBy.Path, askID)
		expired := named(found, events.NameApprovalExpired)
		if len(expired) != 1 {
			t.Fatalf("got %d approval.expired, want 1", len(expired))
		}
		expect(t, "reason", expired[0].Value["reason"], any("no answer within 2d"))
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
		b.expectValidStream(runID)
	})
}

func TestAnApprovalWithNoWithinNeverExpires(t *testing.T) {
	inBubble(t, func(b *bench) {
		step := `{"id":"approval","kind":"approval","approvers":["` + leadSlot + `"]}`
		runID := b.runToRest(planOf(b.t, step), nil)
		pass(24 * 365 * time.Hour)
		b.sweep()
		expect(b.t, "status", b.status(runID), store.RunWaiting)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(b.t, "status after answer", b.status(runID), store.RunCompleted)
	})
}

func TestTheOnFailedChannelHearsOnceAndTheOtherwiseAlertBehavesAsADecline(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		text := planHead + timedAlertAsk + `],"onFailed":{"action":"alert","via":{"slack":"#ops"}}}`
		runID := b.runToRest(decodePlan(t, text), nil)
		pass(twoDays)
		b.sweep()
		messages, err := b.store.Outbox()
		if err != nil {
			t.Fatalf("outbox: %v", err)
		}
		to := []string{}
		for _, message := range messages {
			to = append(to, message.To)
		}
		slices.Sort(to)
		if !slices.Equal(to, []string{"", "#ops", "#s"}) {
			t.Fatalf("got %q, want the request, the onFailed channel and the otherwise channel", to)
		}
		for _, message := range messages {
			if message.To == "#ops" && (!strings.Contains(message.Text, "too slow") || !strings.Contains(message.Text, runID)) {
				t.Errorf("got %q, want the run and the reason", message.Text)
			}
		}
	})
}

func TestTheReopenLeavesTheDeadlineAlone(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		step := `{"id":"approval","kind":"approval","approvers":["` + leadSlot + `","finance"],"count":2,"within":"2d",` +
			`"canChange":["amount"]}`
		b.stub.On(askID, workertest.Script{Map: mapTo(map[string]any{amountKey: 100.0})})
		b.runToRest(planOf(t, step), nil)
		before := pendingApproval(b)
		pass(time.Hour)
		b.answer(before.ID, store.Answer{By: "a", Decision: store.ApprovalApproved})
		pass(time.Hour)
		b.answer(before.ID, store.Answer{By: "b", Decision: store.ApprovalApproved, Change: map[string]any{amountKey: 90.0}})
		after := pendingApproval(b)
		if len(after.Reopened) == 0 {
			t.Fatalf("got no reopened slots")
		}
		expect(t, "deadline", after.ExpiresAt.Equal(before.ExpiresAt), true)
	})
}

func TestTheFakesModeShorteningNeverTouchesWithin(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID := b.runToRest(planOf(b.t, timedAsk), nil)
		pass(3 * time.Second)
		b.sweep()
		expect(b.t, "status", b.status(runID), store.RunWaiting)
		expect(b.t, "deadline is two days off", time.Until(pendingApproval(b).ExpiresAt), twoDays-3*time.Second)
	})
}

func TestAFourEyesApprovalWithOneAnswerSaysWhoAnsweredAndWhoDidNot(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := b.runToRest(planOf(t, timedTwoAsk), nil)
		b.answer(pendingApproval(b).ID, store.Answer{By: personName, Slot: leadSlot, Decision: store.ApprovalApproved})
		pass(time.Hour)
		b.sweep()
		value := named(b.events(runID), events.NameApprovalExpired)[0].Value
		expect(t, "answered by", asText(t, value["answeredBy"]), `["sara"]`)
		expect(t, "waiting for", asText(t, value["waitingFor"]), `["finance"]`)
		b.expectValidStream(runID)
	})
}

func TestTheSweepAndALateAnswerRacingWriteOneExpiryBeforeTheFinish(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := b.runToRest(planOf(t, timedAsk), nil)
		id := pendingApproval(b).ID
		pass(twoDays)
		var racers sync.WaitGroup
		racers.Go(func() { _ = b.engine.ExpireDue() })
		racers.Go(func() { _, _ = b.engine.Answer(id, approveWith(nil)) })
		racers.Go(func() { _ = b.engine.ExpireDue() })
		racers.Wait()
		b.engine.Wait()
		found := b.events(runID)
		expect(t, "approval.expired", len(named(found, events.NameApprovalExpired)), 1)
		expired, finished := -1, -1
		for i, event := range found {
			if event.Name == events.NameApprovalExpired {
				expired = i
			}
			if event.Type == events.TypeStepFinished && event.Status == events.StatusStopped {
				finished = i
			}
		}
		if expired < 0 || finished < expired {
			t.Errorf("approval.expired at %d, STEP_FINISHED stopped at %d", expired, finished)
		}
	})
}

func TestARunStartedAfterAnExpiryReachesTheApprovalAgainAndCanSend(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		unique := `{"id":"refund","kind":"tool","tool":"issue","access":"write","unique":["input.orderId"]}`
		b.stub.On(refundPath, workertest.Script{Map: mapTo(map[string]any{orderKey: "1042"})})
		bound := planOf(t, boundAsk, unique)
		input := map[string]any{orderKey: "1042"}
		first := b.runToRest(bound, input)
		pass(twoDays)
		b.sweep()
		expect(t, "first run", b.status(first), store.RunStopped)
		second := b.runToRest(bound, input)
		expect(t, "second run waits", b.status(second), store.RunWaiting)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		t.Log(asText(t, b.events(second)))
		expect(t, "second run", b.status(second), store.RunCompleted)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
	})
}

func TestTheWatchStopsOnCancelAndWaitNeverWaitsOnADeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		defer b.engine.Close()
		runID := b.runToRest(planOf(t, timedAsk), nil)
		started := time.Now()
		ctx, cancel := context.WithCancel(t.Context())
		var watch sync.WaitGroup
		watch.Go(func() { b.engine.WatchExpiry(ctx) })
		synctest.Wait()
		b.engine.Wait()
		expect(t, "Wait took no time", time.Since(started), 0)
		pass(twoDays + time.Second)
		synctest.Wait()
		b.engine.Wait()
		expect(t, "status", b.status(runID), store.RunStopped)
		cancel()
		watch.Wait()
	})
}

func TestARunThatEndedElsewhereHasNothingToStop(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		parallel := `{"id":"both","kind":"parallel","steps":[` + timedAsk + `,` +
			`{"id":"lookup","kind":"tool","tool":"find"}]}`
		b.stub.On("both.lookup", alwaysFails())
		runID := b.runToRest(planOf(t, parallel), nil)
		ended := b.status(runID)
		pass(twoDays)
		b.sweep()
		expect(t, "status", b.status(runID), ended)
		if ended == store.RunFailed {
			expect(t, "no expiry after the end", len(named(b.events(runID), events.NameApprovalExpired)), 0)
		}
	})
}

func TestASecondSweepChangesNothing(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID := b.runToRest(planOf(b.t, timedAsk), nil)
		expect(b.t, "status", b.status(runID), store.RunWaiting)
		pass(twoDays)
		b.sweep()
		b.sweep()
		expect(b.t, "second sweep changes nothing", len(named(b.events(runID), events.NameApprovalExpired)), 1)
	})
}
