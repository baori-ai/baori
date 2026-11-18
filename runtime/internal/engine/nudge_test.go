package engine_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	remindLength = 4 * time.Hour
	oneDay       = 24 * time.Hour
	nudgedAsk    = `{"id":"approval","kind":"approval","approvers":["` + leadSlot + `"],"via":{"email":true},` +
		`"remindAfter":"4h","escalateAfter":"1d","escalateTo":["support-manager"],"within":"2d"}`
	busyNudged = `{"id":"group","kind":"parallel","steps":[` + nudgedAsk + `,{"id":"coolOff","kind":"wait","for":"7d"}]}`
	reminderTo = "Reminder: "
	defaultAsk = `{"id":"approval","kind":"approval","approvers":["` + leadSlot + `"],"via":{"email":true},` +
		`"remindAfter":"1d","remindAgainAfter":"3d","escalateAfter":"5d","escalateTo":["support-manager"],` +
		`"within":"7d","otherwise":{"action":"stop","reason":"no approval within 7 days"}}`
	escalatedTo = "Escalated to support-manager: "
)

func nudgesOf(b *bench, runID string) (int, int) {
	b.t.Helper()
	found := b.events(runID)
	return len(named(found, events.NameApprovalReminded)), len(named(found, events.NameApprovalEscalated))
}

func outboxStarting(b *bench, words string) int {
	b.t.Helper()
	messages, err := b.store.Outbox()
	if err != nil {
		b.t.Fatalf("reading the outbox: %v", err)
	}
	count := 0
	for _, message := range messages {
		if strings.HasPrefix(message.Text, words) {
			count++
		}
	}
	return count
}

func expectNudges(b *bench, runID string, reminded, escalated int) {
	b.t.Helper()
	gotReminded, gotEscalated := nudgesOf(b, runID)
	expect(b.t, "approval.reminded", gotReminded, reminded)
	expect(b.t, "approval.escalated", gotEscalated, escalated)
	expect(b.t, "reminders sent", outboxStarting(b, reminderTo), reminded)
	expect(b.t, "escalations sent", outboxStarting(b, escalatedTo), escalated)
}

func TestAC1TheRefundsReminderAndEscalationReachPeopleOnceBeforeItStops(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID := b.runToRest(planOf(b.t, nudgedAsk), nil)
		pass(remindLength - time.Second)
		b.sweep()
		expectNudges(b, runID, 0, 0)
		pass(time.Second)
		b.sweep()
		b.sweep()
		expectNudges(b, runID, 1, 0)
		pass(oneDay - remindLength)
		b.sweep()
		expectNudges(b, runID, 1, 1)
		escalated := named(b.events(runID), events.NameApprovalEscalated)[0]
		expect(b.t, "escalated to", fmt.Sprint(escalated.Value["escalateTo"]), "[support-manager]")
		expect(b.t, "status", b.status(runID), store.RunWaiting)
		pass(oneDay)
		b.sweep()
		expectNudges(b, runID, 1, 1)
		expect(b.t, "status", b.status(runID), store.RunStopped)
		b.expectValidStream(runID)
	})
}

func TestAC2AnApprovalAnsweredBeforeItsReminderIsNeverNudged(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID := b.runToRest(planOf(b.t, nudgedAsk), nil)
		pass(time.Hour)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		pass(twoDays)
		b.sweep()
		expectNudges(b, runID, 0, 0)
		expect(b.t, "status", b.status(runID), store.RunCompleted)
	})
}

func TestAC3ARunWhoseDriveIsBusyIsRemindedWithoutTheSweepWaiting(t *testing.T) {
	inLiveBubble(t, func(b *bench) {
		t := b.t
		busy := b.start(planOf(t, busyNudged), nil)
		synctest.Wait()
		pass(remindLength)
		swept := returnsWhileHeld(func() {
			if err := b.engine.ExpireDue(); err != nil {
				t.Errorf("sweeping: %v", err)
			}
		})
		if !swept {
			t.Fatal("the sweep waited on the busy run's lock")
		}
		synctest.Wait()
		expectNudges(b, busy, 1, 0)
		expect(t, "still waiting for a person", len(named(b.events(busy), events.NameApprovalExpired)), 0)
		pass(twoDays)
		b.engine.Wait()
		b.sweep()
		expectNudges(b, busy, 1, 1)
		expect(t, "the busy run stops at its deadline", b.status(busy), store.RunStopped)
	})
}

func TestANudgeThatWaitedForTheLockIsDroppedOnceTheApprovalIsAnswered(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID := b.runToRest(planOf(b.t, nudgedAsk), nil)
		pass(remindLength)
		release := b.engine.HoldRun(runID)
		if err := b.engine.ExpireDue(); err != nil {
			b.t.Fatalf("sweeping: %v", err)
		}
		answer := store.Answer{By: "a", Slot: leadSlot, Decision: store.ApprovalApproved, Revision: 1, At: time.Now()}
		if _, err := b.store.AnswerApproval(pendingApproval(b).ID, answer); err != nil {
			b.t.Fatalf("answering: %v", err)
		}
		release()
		b.engine.Wait()
		expectNudges(b, runID, 0, 0)
	})
}

func TestAC8TheDefaultTimingRemindsOnDayOneAndThreeEscalatesOnFiveAndStopsOnSeven(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID := b.runToRest(planOf(b.t, defaultAsk), nil)
		pass(oneDay)
		b.sweep()
		expectNudges(b, runID, 1, 0)
		pass(2 * oneDay)
		b.sweep()
		b.sweep()
		expectNudges(b, runID, 2, 0)
		pass(2 * oneDay)
		b.sweep()
		expectNudges(b, runID, 2, 1)
		expect(b.t, "status", b.status(runID), store.RunWaiting)
		pass(2*oneDay - time.Second)
		b.sweep()
		expect(b.t, "status", b.status(runID), store.RunWaiting)
		pass(time.Second)
		b.sweep()
		expectNudges(b, runID, 2, 1)
		expect(b.t, "status", b.status(runID), store.RunStopped)
		b.expectValidStream(runID)
	})
}

func TestAC9AnApprovalDecidedOnDayTwoGetsNoLaterReminderEscalationOrExpiry(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID := b.runToRest(planOf(b.t, defaultAsk), nil)
		pass(oneDay)
		b.sweep()
		pass(oneDay)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		pass(6 * oneDay)
		b.sweep()
		expectNudges(b, runID, 1, 0)
		expect(b.t, "expired", len(named(b.events(runID), events.NameApprovalExpired)), 0)
		expect(b.t, "status", b.status(runID), store.RunCompleted)
	})
}

// preB4Refund is the refund example plan as compiled before B4: the same plan with no remindAgainAfter key, which B4
// added to the example.
func preB4Refund(t *testing.T) *plan.Plan {
	t.Helper()
	secondReminder := regexp.MustCompile(`\s*"remindAgainAfter": "[^"]*",`)
	return decodePlan(t, secondReminder.ReplaceAllString(string(contractFile(t, "plan.json")), ""))
}

// TestAC22APlanCompiledBeforeB4SendsNoSecondReminder runs the refund example plan as compiled before B4: its approval
// names no remindAgainAfter, so it is reminded once, escalated once and stops at its deadline.
func TestAC22APlanCompiledBeforeB4SendsNoSecondReminder(t *testing.T) {
	inBubble(t, func(b *bench) {
		refund := preB4Refund(b.t)
		for _, step := range refund.Steps {
			if step.Kind == "approval" && !step.RemindAgainAfter.IsZero() {
				t.Fatalf("the fixture's approval %s names a second reminder", step.ID)
			}
		}
		scriptRefund(b, 140)
		runID := b.runToRest(refund, refundTicket())
		expect(t, "status", b.status(runID), store.RunWaiting)
		for range 8 {
			pass(remindLength)
			b.sweep()
		}
		pass(oneDay)
		b.sweep()
		reminded, escalated := nudgesOf(b, runID)
		expect(t, "approval.reminded", reminded, 1)
		expect(t, "approval.escalated", escalated, 1)
		expect(t, "status", b.status(runID), store.RunStopped)
	})
}
