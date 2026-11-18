package engine_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/tickets"
)

// AC-11: the pin of TD-01M7QCASWN89DSES1BGXBVFCCG, flipped by B4: a passed ticket deadline no longer leaves the run
// waiting.
func TestTD01M7QCASWN89DSES1BGXBVFCCGAC11APassedTicketDeadlineFailsTheStepAndTheTicketStaysRefused(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		e := b.slowEngine()
		defer e.Close()
		ticket := parks(b)
		runID, _ := e.Start(engine.StartRequest{Plan: planOf(t, slowStep("read"))})
		e.Wait()
		pass(time.Until(ticket.Deadline) + time.Second)
		if err := e.ExpireDue(); err != nil {
			t.Fatalf("sweeping: %v", err)
		}
		e.Wait()
		answers := tickets.Handler(e, ticketKey(), time.Now, slog.New(slog.DiscardHandler))
		_, token, _ := strings.Cut(ticket.URL, tickets.Path)
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, tickets.Path+token,
			strings.NewReader(`{"verified":true}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		answers.ServeHTTP(w, r)
		e.Wait()
		expect(t, "answer", w.Code, http.StatusGone)
		if status := b.status(runID); status == store.RunWaiting {
			t.Errorf("the run still waits after its ticket deadline passed")
		}
		step := b.stepResult(runID, verifyStep)
		expect(t, "step", step.Status, events.StatusFailed)
		expect(t, "expired", step.Expired, true)
	})
}
