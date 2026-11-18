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

func TestTD01M7QCASWN89DSES1BGXBVFCCGAPassedTicketDeadlineIsRefusedAndTheRunStaysWaiting(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		e := b.slowEngine()
		defer e.Close()
		ticket := parks(b)
		runID, _ := e.Start(engine.StartRequest{Plan: planOf(t, slowStep("read"))})
		e.Wait()
		late := func() time.Time { return ticket.Deadline.Add(time.Minute) }
		answers := tickets.Handler(e, ticketKey(), late, slog.New(slog.DiscardHandler))
		_, token, _ := strings.Cut(ticket.URL, tickets.Path)
		path := tickets.Path + token
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(`{"verified":true}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		answers.ServeHTTP(w, r)
		e.Wait()
		expect(t, "answer", w.Code, http.StatusGone)
		expect(t, "status", b.status(runID), store.RunWaiting)
		expect(t, "step", b.stepResult(runID, "verify").Status, events.StatusWaiting)
	})
}
