package earlyevent_test

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/earlyevent"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const (
	paidEvent = "paid"
	runOne    = "run_1"
)

var errBroken = errors.New("the store is down")

type broken struct{ store.Store }

func (broken) HoldAnswer(store.TicketAnswer, int) (bool, error)   { return false, errBroken }
func (broken) ForgetHeld(string, int) (int, error)                { return 0, errBroken }
func (broken) TicketAnswers(string) ([]store.TicketAnswer, error) { return nil, errBroken }

// many forgets a full batch once, then fewer.
type many struct {
	store.Store
	calls *int
}

func (m many) ForgetHeld(_ string, limit int) (int, error) {
	*m.calls++
	return map[bool]int{true: limit, false: 1}[*m.calls == 1], nil
}

func paid(source string, payload any, later time.Duration) earlyevent.Early {
	at := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC).Add(later)
	return earlyevent.Early{RunID: runOne, Event: paidEvent, Source: source, Payload: payload, At: at}
}

func TestABroadcastAHeldEventGivenAgainAndATicketAnswerAreNotHeld(t *testing.T) {
	s := memory.New()
	for _, d := range []earlyevent.Early{
		{Event: paidEvent}, {RunID: runOne, Event: paidEvent, Again: true}, {RunID: runOne, Event: "ticket:verify#1"},
	} {
		if _, err := earlyevent.Hold(s, d); err != nil {
			t.Fatal(err)
		}
	}
	if held, _ := s.TicketAnswers(runOne); len(held) != 0 {
		t.Errorf("held %+v", held)
	}
}

func TestAC24AFullStepRefusesTheEarlyEventAndLogsTheStepTheSenderAndTheReason(t *testing.T) {
	var logs bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(before) })
	s := memory.New()
	for n := range earlyevent.Most {
		if _, err := earlyevent.Hold(s, paid("stripe", n, 0)); err != nil {
			t.Fatalf("holding event %d: %v", n, err)
		}
	}
	_, err := earlyevent.Hold(s, paid("stripe", earlyevent.Most, 0))
	line := logs.String()
	if !errors.Is(err, store.ErrHeldFull) || !strings.Contains(line, "step=~event/paid") ||
		!strings.Contains(line, "sender=stripe") || !strings.Contains(line, "reason=") {
		t.Errorf("got %v and log %q", err, line)
	}
}

func TestAHeldEventIsTakenOnlyFromItsSenderAndWhenItFits(t *testing.T) {
	s := memory.New()
	_, _ = earlyevent.Hold(s, paid("stripe", "bad", 0))
	_, _ = earlyevent.Hold(s, paid("stripe", "good", time.Second))
	answers, _ := s.TicketAnswers(runOne)
	fits := func(payload any) error {
		return map[bool]error{true: nil, false: errBroken}[payload == "good"]
	}
	if _, found := earlyevent.Take(answers, paidEvent, "mollie", fits); found {
		t.Error("an event of another sender was taken")
	}
	held, found := earlyevent.Take(answers, paidEvent, "", fits)
	if _, payload := earlyevent.Parts(held); !found || payload != "good" {
		t.Errorf("got %+v %v, want the event that fits", held, found)
	}
	if event, ok := earlyevent.Event(held.Path); !ok || event != paidEvent {
		t.Errorf("the held path names %q %v", event, ok)
	}
}

func TestAStoreThatCannotHoldOrForgetIsReported(t *testing.T) {
	if _, err := earlyevent.Hold(broken{memory.New()}, paid("", 1, 0)); !errors.Is(err, errBroken) {
		t.Errorf("hold: %v", err)
	}
	if err := earlyevent.Forget(broken{memory.New()}); !errors.Is(err, errBroken) {
		t.Errorf("forget: %v", err)
	}
	calls := 0
	if err := earlyevent.Forget(many{memory.New(), &calls}); err != nil || calls != 2 {
		t.Errorf("forget pages until a short batch: %v after %d calls", err, calls)
	}
}
