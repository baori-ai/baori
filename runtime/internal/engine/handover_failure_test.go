package engine_test

import (
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	team      = "finance"
	toFinance = `"otherwise":{"action":"handover","to":"` + team + `"}`
	paysOut   = `{"id":"payout","kind":"tool","tool":"payout","access":"read","title":"pay the refund",` +
		toFinance + `}`
	financeLead  = `{"id":"ask","kind":"approval","approvers":["support-lead"]}`
	stopSentence = "the bank did not answer"
	paysOrStops  = `{"id":"payout","kind":"tool","tool":"payout","access":"read",` +
		`"otherwise":{"action":"stop","reason":"` + stopSentence + `"}}`
	bankError = "iban NL00BANK0123456789"
)

// failing makes the payout step fail each time it is run.
func failing(b *bench) {
	b.stub.On("payout", workertest.Script{Execute: alwaysFailsWith(errors.New(bankError))})
}

// toldFinance fails unless finance was told exactly once of the run, in the sentence of a failed step.
func toldFinance(b *bench, runID string) {
	b.t.Helper()
	messages, err := b.store.Outbox()
	want := "Run " + runID + " of demo is handed to finance: the step pay the refund failed."
	if err != nil || len(messages) != 1 || messages[0].Channel != "team" || messages[0].To != team ||
		messages[0].Text != want {
		b.t.Fatalf("the outbox holds %+v (%v), want one message to finance that says %q", messages, err, want)
	}
}

func finished(b *bench, runID string) events.Event {
	b.t.Helper()
	found := typed(b.events(runID), events.TypeRunFinished)
	if len(found) != 1 || found[0].Outcome != events.OutcomeStopped || found[0].StoppedBy == nil {
		b.t.Fatalf("the run ended with %+v, want one stop that names its step", found)
	}
	return found[0]
}

func TestAC155AFailedStepHandsItsRunToTheTeamOnceAlsoAfterAResume(t *testing.T) {
	inBubble(t, func(b *bench) {
		failing(b)
		runID := b.runToRest(planOf(b.t, financeLead, paysOut), nil)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		b.engine.Wait()
		toldFinance(b, runID)
		if ended := finished(b, runID); ended.StoppedBy.Path != "payout" || ended.Reason != "" {
			b.t.Errorf("the run ended with %+v, want it stopped by the payout with no reason", ended)
		}
		run, _, err := b.store.LoadRun(runID)
		if err != nil {
			b.t.Fatal(err)
		}
		run.Status = store.RunRunning
		if err := b.store.UpdateRun(run); err != nil {
			b.t.Fatal(err)
		}
		b.engine.Close()
		<-time.After(time.Hour)
		again := b.comesBack(nil)
		defer again.Close()
		expect(b.t, "status after the resume", b.status(runID), store.RunStopped)
		toldFinance(b, runID)
		expect(b.t, "payouts", b.sends("payout"), 1)
	})
}

func TestAC155AStepThatStopsWithAReasonPutsItInTheOutcome(t *testing.T) {
	inBubble(t, func(b *bench) {
		failing(b)
		runID := b.runToRest(planOf(b.t, paysOrStops), nil)
		expect(b.t, "reason", finished(b, runID).Reason, stopSentence)
		if messages, err := b.store.Outbox(); err != nil || len(messages) != 0 {
			b.t.Errorf("a stop told somebody: %+v (%v)", messages, err)
		}
		b.expectValidStream(runID)
	})
}
