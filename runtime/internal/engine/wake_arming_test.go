package engine_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

const deadlineAsk = `{"id":"approval","kind":"approval","approvers":["` + leadSlot + `"],"via":{"email":true},` +
	`"within":"2d"}`

type wakeRig struct {
	*bench
	recorder *wakestest.Recorder
	logs     *bytes.Buffer
}

// inWakeBubble runs a test on the fake clock with an engine that arms its wakes in a recorder.
func inWakeBubble(t *testing.T, body func(w *wakeRig)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		w := &wakeRig{bench: newBench(t), recorder: &wakestest.Recorder{}, logs: &bytes.Buffer{}}
		w.engine.Close()
		w.useWakes(nil)
		defer func() { w.engine.Close() }()
		body(w)
	})
}

func (w *wakeRig) useWakes(live models.Caller) {
	w.engine.Close()
	options := engine.Options{
		Store: w.store, Worker: w.stub, Hub: w.hub, IDs: w.ids, Approvers: approverstest.Shop(), Wakes: w.recorder,
		Logger: slog.New(slog.NewJSONHandler(w.logs, nil)),
	}
	if live != nil {
		options.Models = &engine.Models{Table: liveTable(), Callers: map[string]models.Caller{anthropic: live}}
	}
	w.engine = engine.New(options)
}

// armed is the one-time wake the recorder was asked to arm under a name that starts as given.
func (w *wakeRig) armed(start string) wakes.Wake {
	w.t.Helper()
	for _, call := range w.recorder.Of(wakestest.VerbOnce) {
		if strings.HasPrefix(call.Wake.Name, start) {
			return call.Wake
		}
	}
	w.t.Fatalf("no wake starting %s was armed, got %+v", start, w.recorder.Calls())
	return wakes.Wake{}
}

// fire delivers a wake at its time, or now when its time has passed, as guard wake does, and waits for what it moved.
func (w *wakeRig) fire(wake wakes.Wake) {
	w.t.Helper()
	if wait := time.Until(wake.At); wait > 0 {
		pass(wait)
	}
	handler := wakes.Handler{Sweep: w.engine, Logger: slog.New(slog.DiscardHandler)}
	if outcome, err := handler.Handle(context.Background(), wake); outcome != wakes.OutcomeSwept || err != nil {
		w.t.Fatalf("the wake %s gave %s and %v", wake.Name, outcome, err)
	}
	w.engine.Wait()
}

func TestAC83AnApprovalArmsItsReminderEscalationAndDeadlineAndEachFiresThroughItsWake(t *testing.T) {
	inWakeBubble(t, func(w *wakeRig) {
		runID := w.runToRest(planOf(w.t, nudgedAsk), nil)
		approval := pendingApproval(w.bench)
		if got := w.recorder.Of(wakestest.VerbOnce); len(got) != 3 {
			t.Fatalf("got %+v, want the reminder, escalation and deadline wakes", got)
		}
		w.fire(w.armed("remind-"))
		expectNudges(w.bench, runID, 1, 0)
		w.fire(w.armed("escalate-"))
		expectNudges(w.bench, runID, 1, 1)
		deadline := w.armed("expire-")
		if !deadline.At.Equal(approval.ExpiresAt) {
			t.Fatalf("the deadline wake is at %v, want %v", deadline.At, approval.ExpiresAt)
		}
		w.fire(deadline)
		expect(t, "status", w.status(runID), store.RunStopped)
		if len(named(w.events(runID), events.NameApprovalExpired)) != 1 {
			t.Error("the deadline wake did not expire the approval")
		}
	})
}

func TestAC89AnApproverSeesTheApprovalExpiredWithinAMinuteOfItsDeadline(t *testing.T) {
	inWakeBubble(t, func(w *wakeRig) {
		runID := w.runToRest(planOf(w.t, deadlineAsk), nil)
		approval := pendingApproval(w.bench)
		w.fire(w.armed("expire-"))
		if late := time.Since(approval.ExpiresAt); late > time.Minute {
			t.Errorf("expired %v after the deadline", late)
		}
		seen, err := w.store.Approval(approval.ID)
		if err != nil || seen.Status != store.ApprovalExpired || w.status(runID) != store.RunStopped {
			t.Errorf("the approver sees %s (%v) on a %s run", seen.Status, err, w.status(runID))
		}
	})
}

func TestAC91AnApprovalWhoseWakesCannotBeArmedIsKeptLoggedAndExpiredByTheDailySweep(t *testing.T) {
	inWakeBubble(t, func(w *wakeRig) {
		w.recorder.FailWith(func(wakestest.Call) error {
			return &wakes.Refusal{Status: 503, Code: "InternalServerException", Action: "POST /schedules"}
		})
		runID := w.runToRest(planOf(w.t, deadlineAsk), nil)
		approval := pendingApproval(w.bench)
		if got := w.recorder.Of(wakestest.VerbOnce); len(got) != wakes.ArmAttempts {
			t.Fatalf("the engine made %d arm attempts, want %d", len(got), wakes.ArmAttempts)
		}
		logged := w.logs.String()
		for _, want := range []string{"wake not armed", approval.ID, "expire-", `"status":503`, "InternalServerException"} {
			if !strings.Contains(logged, want) {
				t.Errorf("the log lacks %s: %s", want, logged)
			}
		}
		daily, _ := wakes.Daily()
		daily.At = approval.ExpiresAt.Add(time.Hour)
		w.fire(daily)
		expect(t, "status", w.status(runID), store.RunStopped)
	})
}

func TestAC96AReminderWakeAfterTheAnswerSendsNoReminder(t *testing.T) {
	inWakeBubble(t, func(w *wakeRig) {
		runID := w.runToRest(planOf(w.t, nudgedAsk), nil)
		w.answer(pendingApproval(w.bench).ID, approveWith(nil))
		w.fire(w.armed("remind-"))
		expectNudges(w.bench, runID, 0, 0)
		expect(t, "status", w.status(runID), store.RunCompleted)
	})
}

func TestAC97EscalationAndDeadlineWakesAfterTheAnswerChangeNothing(t *testing.T) {
	inWakeBubble(t, func(w *wakeRig) {
		runID := w.runToRest(planOf(w.t, nudgedAsk), nil)
		approval := pendingApproval(w.bench)
		w.answer(approval.ID, approveWith(nil))
		w.fire(w.armed("escalate-"))
		w.fire(w.armed("expire-"))
		expectNudges(w.bench, runID, 0, 0)
		kept, err := w.store.Approval(approval.ID)
		if err != nil || kept.Status != store.ApprovalApproved || w.status(runID) != store.RunCompleted {
			t.Errorf("the approval is %s (%v) on a %s run, want it approved", kept.Status, err, w.status(runID))
		}
	})
}

func TestAC98AReminderAndAnEscalationDeliveredTwiceAreEachSentOnce(t *testing.T) {
	inWakeBubble(t, func(w *wakeRig) {
		runID := w.runToRest(planOf(w.t, nudgedAsk), nil)
		remind, escalated := w.armed("remind-"), w.armed("escalate-")
		w.fire(remind)
		w.fire(remind)
		w.fire(escalated)
		w.fire(escalated)
		expectNudges(w.bench, runID, 1, 1)
	})
}

func TestAC100ADailySweepDeliveredTwiceChangesNothingTheSecondTime(t *testing.T) {
	inWakeBubble(t, func(w *wakeRig) {
		runID := w.runToRest(planOf(w.t, nudgedAsk), nil)
		daily, _ := wakes.Daily()
		daily.At = pendingApproval(w.bench).ExpiresAt.Add(time.Hour)
		w.fire(daily)
		first, outbox := len(w.events(runID)), outboxStarting(w.bench, "")
		w.fire(daily)
		if len(w.events(runID)) != first || outboxStarting(w.bench, "") != outbox || w.status(runID) != store.RunStopped {
			t.Errorf("the second sweep wrote %d events and %d messages", len(w.events(runID))-first,
				outboxStarting(w.bench, "")-outbox)
		}
	})
}

func TestAC111AnAnswerAfterTheDeadlineIsRefusedBeforeTheDeadlineWakeRuns(t *testing.T) {
	inWakeBubble(t, func(w *wakeRig) {
		w.runToRest(planOf(w.t, deadlineAsk), nil)
		approval := pendingApproval(w.bench)
		pass(time.Until(approval.ExpiresAt) + time.Second)
		answer := approveWith(nil)
		answer.Revision = w.revisionNow(approval.ID)
		_, err := w.engine.Answer(approval.ID, answer)
		w.engine.Wait()
		if !errors.Is(err, store.ErrApprovalExpired) {
			t.Errorf("a late answer got %v, want it refused as expired", err)
		}
	})
}

func parkedWithWakes(w *wakeRig) string {
	w.t.Helper()
	w.useWakes(&scripted{answers: map[string][]models.Answer{haiku: {
		answered(map[string]any{answerKey: "a"}, 2000), answered(map[string]any{answerKey: "b"}, 10),
	}}})
	text := `{"plan":1,"agent":"demo","version":"1.0.0","connections":["anthropic:read"],` +
		`"budget":{"run":{"money":{"amount":2,"currency":"EUR"}},` + parkSetting + `},` +
		`"steps":[` + aiSingle + `,` + aiSecond + `]}`
	return w.runToRest(decodePlan(w.t, text), map[string]any{})
}

func TestAC83ARunParkedAtItsBudgetArmsItsStopAndTheWakeStopsIt(t *testing.T) {
	inWakeBubble(t, func(w *wakeRig) {
		runID := parkedWithWakes(w)
		run, _, _ := w.store.LoadRun(runID)
		park := w.armed("park-")
		if !park.At.Equal(run.ParkedAt.Add(time.Hour).UTC()) || run.Reason != store.ReasonBudget {
			t.Fatalf("the park wake is at %v for a run parked at %v", park.At, run.ParkedAt)
		}
		w.fire(park)
		expect(t, "status", w.status(runID), store.RunStopped)
	})
}

func TestAC99AParkWakeLeavesARunWhoseBudgetWasRaisedAlone(t *testing.T) {
	inWakeBubble(t, func(w *wakeRig) {
		runID := parkedWithWakes(w)
		park := w.armed("park-")
		if err := w.engine.AnswerBudget(runID, engine.BudgetAnswer{Raise: 5, By: personName}); err != nil {
			t.Fatal(err)
		}
		w.engine.Wait()
		w.fire(park)
		expect(t, "status", w.status(runID), store.RunCompleted)
	})
}
