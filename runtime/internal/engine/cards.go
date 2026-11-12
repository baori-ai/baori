package engine

import (
	"log/slog"

	"github.com/baori-ai/baori/runtime/internal/events"
)

// cardsShown is where the cards of one note belong: the run, the approval step and its trace.
type cardsShown struct {
	runID      string
	step       *events.StepRef
	trace      *events.Trace
	approvalID string
}

// recordCards writes notify.sent for each card a channel reports, under the run's lock.
func (e *Engine) recordCards(shown cardsShown, sent []CardSent) {
	if len(sent) == 0 {
		return
	}
	defer e.lockRun(shown.runID)()
	for _, card := range sent {
		value := map[string]any{
			keyStep: shown.step, "channel": card.Connection, "to": card.To, keyApproval: shown.approvalID,
			"card": card.Card,
		}
		if card.Thread != "" {
			value["thread"] = card.Thread
		}
		if card.Reason != "" {
			value[keyReason] = card.Reason
		}
		stamped := events.Custom(events.NameNotifySent, value)
		stamped.RunID = shown.runID
		stamped.Timestamp = events.Stamp{Time: e.options.Clock.Now()}
		stamped.Trace = shown.trace
		if _, err := e.options.Store.AppendEvent(shown.runID, stamped); err != nil {
			e.options.Logger.Error("a card could not be recorded", slog.String("runId", shown.runID),
				slog.Any("error", err))
			return
		}
		e.options.Hub.Notify(shown.runID)
	}
}
