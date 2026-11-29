// Package cards records the cards an approval channel reports it showed, as notify.sent events on the run they belong
// to, under the run's lock and only while what they show is still pending.
package cards

import (
	"log/slog"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Shown is where the cards of one note belong: the run, the approval step and its trace. Settled says the note shows
// an approval that was no longer pending when it was sent.
type Shown struct {
	RunID      string
	Step       *events.StepRef
	Trace      *events.Trace
	ApprovalID string
	Settled    bool
}

// Store is what the cards read and write of the store.
type Store interface {
	LoadRun(runID string) (store.Run, []store.StepResult, error)
	AppendEvent(runID string, e store.Event) (int, error)
}

// Recorder writes the cards a channel reports. Lock takes a run's lock and gives back the release; Hub tells the
// run's watchers of each event written.
type Recorder struct {
	Store  Store
	Lock   func(runID string) func()
	Now    func() time.Time
	Logger *slog.Logger
	Hub    *events.Hub
}

// Record writes notify.sent for each card a channel reports, under the run's lock. A report that comes after the run
// ended is left to the card's own record, so RUN_FINISHED stays the last event of the stream. So is every report of an
// approval answered, declined or expired: the run resumes at once and holds its lock, so whether such a report beat
// it to the lock would only say how fast the machine was (D-01M7S2AV1P0B6H9JFAKF7EAKTB).
func (c Recorder) Record(shown Shown, sent []seams.CardSent) {
	if len(sent) == 0 || shown.Settled {
		return
	}
	defer c.Lock(shown.RunID)()
	if run, _, err := c.Store.LoadRun(shown.RunID); err == nil && stepplan.Final(run.Status) {
		return
	}
	for _, card := range sent {
		stamped := events.Custom(events.NameNotifySent, valueOf(shown, card))
		stamped.RunID = shown.RunID
		stamped.Timestamp = events.Stamp{Time: c.Now()}
		stamped.Trace = shown.Trace
		if _, err := c.Store.AppendEvent(shown.RunID, stamped); err != nil {
			c.Logger.Error("a card could not be recorded", slog.String("runId", shown.RunID), slog.Any("error", err))
			return
		}
		c.Hub.Notify(shown.RunID)
	}
}

// valueOf is the value of the notify.sent event of one card.
func valueOf(shown Shown, card seams.CardSent) map[string]any {
	value := map[string]any{
		"step": shown.Step, "channel": card.Connection, "to": card.To, "approvalId": shown.ApprovalID, "card": card.Card,
	}
	if card.Thread != "" {
		value["thread"] = card.Thread
	}
	if card.Reason != "" {
		value["reason"] = card.Reason
	}
	return value
}
