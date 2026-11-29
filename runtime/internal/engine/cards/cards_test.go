package cards_test

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/cards"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

// runA is the run of every test.
const runA = "run-a"

// refusing is a store that refuses every event it is given.
type refusing struct{ *memory.Store }

func (refusing) AppendEvent(string, store.Event) (int, error) {
	return 0, errors.New("the disk is full")
}

func recorder(t *testing.T, held cards.Store, logs *bytes.Buffer) cards.Recorder {
	t.Helper()
	return cards.Recorder{
		Store: held, Now: func() time.Time { return time.Unix(10, 0) }, Hub: events.NewHub(),
		Lock:   func(string) func() { return func() {} },
		Logger: slog.New(slog.NewTextHandler(logs, nil)),
	}
}

func runWith(t *testing.T, status string) *memory.Store {
	t.Helper()
	held := memory.New()
	if err := held.CreateRun(store.Run{ID: runA, Status: status}); err != nil {
		t.Fatal(err)
	}
	return held
}

func sentEvents(t *testing.T, held *memory.Store) []store.Event {
	t.Helper()
	found, err := held.Events(runA, 0)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestEachReportedCardIsRecordedWithItsThreadAndReason(t *testing.T) {
	held := runWith(t, store.RunWaiting)
	shown := cards.Shown{RunID: runA, Step: &events.StepRef{ID: "ask"}, ApprovalID: "apr-1"}
	recorder(t, held, &bytes.Buffer{}).Record(shown, []seams.CardSent{
		{Connection: "slack", To: "ann", Card: "c1", Thread: "t1", Reason: "on call"},
		{Connection: "email", To: "bob", Card: "c2"},
	})
	got := sentEvents(t, held)
	if len(got) != 2 {
		t.Fatalf("recorded %d events, want 2", len(got))
	}
	first, second := got[0].Value, got[1].Value
	if got[0].Name != events.NameNotifySent || first["thread"] != "t1" || first["reason"] != "on call" ||
		first["approvalId"] != "apr-1" || second["thread"] != nil || second["reason"] != nil {
		t.Errorf("the recorded cards are %+v and %+v", first, second)
	}
}

func TestNoCardIsRecordedForASettledApprovalOrAnEmptyReport(t *testing.T) {
	held := runWith(t, store.RunWaiting)
	r := recorder(t, held, &bytes.Buffer{})
	r.Record(cards.Shown{RunID: runA, Settled: true}, []seams.CardSent{{Card: "c1"}})
	r.Record(cards.Shown{RunID: runA}, nil)
	if got := sentEvents(t, held); len(got) != 0 {
		t.Errorf("recorded %d events, want none", len(got))
	}
}

func TestNoCardIsRecordedOnceTheRunEnded(t *testing.T) {
	held := runWith(t, store.RunCompleted)
	recorder(t, held, &bytes.Buffer{}).Record(cards.Shown{RunID: runA}, []seams.CardSent{{Card: "c"}})
	if got := sentEvents(t, held); len(got) != 0 {
		t.Errorf("recorded %d events after the run ended, want none", len(got))
	}
}

func TestACardTheStoreRefusesIsLoggedAndTheRestAreLeft(t *testing.T) {
	logs := &bytes.Buffer{}
	held := refusing{runWith(t, store.RunWaiting)}
	recorder(t, held, logs).Record(cards.Shown{RunID: runA}, []seams.CardSent{{Card: "a"}, {Card: "b"}})
	if got := strings.Count(logs.String(), "a card could not be recorded"); got != 1 {
		t.Errorf("logged the refusal %d times, want once: %s", got, logs.String())
	}
}
