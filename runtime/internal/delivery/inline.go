package delivery

import (
	"context"
	"log/slog"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/split"
)

// inlineDue says whether the guard ending a run at now sends its first attempt at once: inline sending is on and the
// invocation has an end at least split.LowTime away, or none, as on a server.
func (o *Outbox) inlineDue(now time.Time) bool {
	return o.inline != nil && !split.Between(o.end, now).Split
}

// Inline sends attempt 1 of a run's delivery at once, under the delivery lease held until the armed deliver-<run>-1
// wake is due, and with the same claim a wake makes: the run re-read, pending at attempt 1. A delivered attempt is
// written sent, so the wake then sends nothing. A failed, refused or interrupted one is left as it was, pending at
// attempt 1, so the wake sends attempt 1. Delivery stays at least once: when the guard stops after the receiver took
// attempt 1 and before the write, the wake sends attempt 1 again under the same Baori-Delivery id.
func (h Handler) Inline(ctx context.Context, runID string, until time.Time) {
	release, took, err := h.claim(runID, until)
	if err != nil || !took {
		return
	}
	defer release()
	run, due, err := h.due(runID, 1)
	if err != nil || !due {
		return
	}
	outcome, err := h.attempt(ctx, run)
	if err == nil && outcome.Delivered {
		err = h.settle(ctx, run, outcome)
	}
	if err == nil && outcome.Delivered {
		return
	}
	h.logger.LogAttrs(ctx, slog.LevelInfo, "inline delivery attempt left to the wake", slog.String("runId", run.ID),
		slog.String("deliveryId", run.Delivery.ID), slog.String("address", run.Delivery.Address),
		slog.String("outcome", leftBecause(outcome, err)))
}

// leftBecause names why an inline attempt was left to the wake: its failure class, or that it could not be sent or
// recorded, never the error's text.
func leftBecause(outcome Outcome, err error) string {
	switch {
	case err != nil && outcome.Delivered:
		return "delivered, not recorded"
	case err != nil:
		return "not sent"
	}
	return outcome.classOf()
}
