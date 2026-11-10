package modelcall_test

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/modelcall"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// firstPiece is how each streamed answer in these tests starts.
const firstPiece = `{"ty`

// timed is a piece of streamed text a driver hands on after waiting.
type timed struct {
	after time.Duration
	text  string
}

// streamer hands each attempt's pieces to the request's OnText, then ends as its answer says.
type streamer struct {
	attempts [][]timed
	answers  []models.Answer
	asked    []bool
}

func (s *streamer) Call(_ context.Context, req models.Request) models.Answer {
	at := len(s.asked)
	s.asked = append(s.asked, req.OnText != nil)
	for _, part := range s.attempts[at] {
		<-time.After(part.after)
		if req.OnText != nil {
			req.OnText(part.text)
		}
	}
	return s.answers[at]
}

func streamed(t *testing.T, caller *streamer, step modelcall.Step, h *host) store.StepResult {
	t.Helper()
	var res store.StepResult
	synctest.Test(t, func(*testing.T) {
		res = modelcall.Run(context.Background(), liveModels(caller), step, h)
	})
	return res
}

func joinedOf(texts []piece, attempt string) string {
	var all strings.Builder
	last := 0
	for _, p := range texts {
		if p.attempt == attempt {
			if p.sequence != last+1 {
				return "out of order"
			}
			last = p.sequence
			all.WriteString(p.text)
		}
	}
	return all.String()
}

// Proves AC-31.
func TestAC31StreamedTextMergesAboutEvery100msAndJoinsToTheAnswer(t *testing.T) {
	caller := &streamer{
		attempts: [][]timed{{
			{0, firstPiece},
			{30 * time.Millisecond, `pe":`},
			{30 * time.Millisecond, ` "re`},
			{50 * time.Millisecond, `fund`},
			{10 * time.Millisecond, `"}`},
		}},
		answers: []models.Answer{answered(map[string]any{answerKey: "refund"}, 10)},
	}
	step := stepOf(single)
	step.Stream = true
	h := budgeted(100, 0)
	res := streamed(t, caller, step, h)
	if res.Status != events.StatusDone {
		t.Fatalf("status %s: %s", res.Status, res.Error)
	}
	if got := joinedOf(h.texts, "type/1"); got != `{"type": "refund"}` {
		t.Fatalf("joined %q from %+v", got, h.texts)
	}
	if len(h.texts) != 3 {
		t.Fatalf("want the first piece at once, one merge at 110 ms and the rest at the end, got %+v", h.texts)
	}
	if len(h.named(events.NameModelText)) != 0 {
		t.Fatal("streamed text must not be emitted as a stored event")
	}
}

// Proves AC-33.
func TestAC33AStepThatMayNotStreamAsksForNoStream(t *testing.T) {
	caller := &streamer{
		attempts: [][]timed{{{0, `{"type":"refund"}`}}},
		answers:  []models.Answer{answered(map[string]any{answerKey: "refund"}, 10)},
	}
	h := budgeted(100, 0)
	streamed(t, caller, stepOf(single), h)
	if caller.asked[0] || len(h.texts) != 0 {
		t.Fatalf("a step that is not public must not stream: asked %v, sent %+v", caller.asked, h.texts)
	}
}

// Proves AC-32.
func TestAC32ABrokenStreamIsTriedOnceMoreWithAFreshReservationThenFails(t *testing.T) {
	broken := models.Answer{Outcome: models.OutcomeTimeout, Reason: models.ErrStreamBroken.Error()}
	caller := &streamer{
		attempts: [][]timed{{{0, firstPiece}}, {{0, `{"t`}}},
		answers:  []models.Answer{broken, broken},
	}
	step := stepOf(single)
	step.Stream = true
	h := budgeted(100, 0)
	res := streamed(t, caller, step, h)
	if res.Status != events.StatusFailed || res.Attempt != 2 {
		t.Fatalf("want failed after two attempts, got %s after %d", res.Status, res.Attempt)
	}
	if len(h.settled) != 2 || h.settled[0] == h.settled[1] {
		t.Fatalf("want two reservations under fresh ids, got %v", h.settled)
	}
	attempts := h.named(events.NameModelAttempt)
	for _, attempt := range attempts {
		if attempt["estimate"] != true || attempt["outcome"] != models.OutcomeTimeout {
			t.Fatalf("a broken stream settles at its most as an estimate, got %v", attempt)
		}
	}
	if joinedOf(h.texts, "type/1") != firstPiece || joinedOf(h.texts, "type/2") != `{"t` {
		t.Fatalf("each attempt streams under its own id, got %+v", h.texts)
	}
}
