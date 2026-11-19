// Package callback is the callback waiting mode of an AI step: the step reserves its worst cost, starts its call in its
// provider's background mode and parks on the response id, saved in its parked marker. The answer comes back through
// the provider's webhook or the step's check-back, both fetching the response by that id and giving it through the
// same first answer wins path as a ticket; the deadline wake of deadlines.modelCallback ends a wait no answer reached,
// and Stop cancels the response by its id.
package callback

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/checkback"
	"github.com/baori-ai/baori/runtime/internal/engine/modelcall"
	"github.com/baori-ai/baori/runtime/internal/engine/modelmode"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// DefaultOpen is how long a callback step waits when the plan names no modelCallback deadline.
const DefaultOpen = 30 * time.Minute

// Every is the interval of a callback step's check-back, the safety net when a webhook is lost.
const Every = 5 * time.Minute

// The keys of a callback step's parked marker, and of the metadata its background call carries.
const (
	KeyResponse   = "responseId"
	keyConnection = "connection"
	keyModel      = "modelId"
	keyCall       = "call"
	keyRun        = "run"
	keyStep       = "step"
	keyAttempt    = "attempt"
	keyMode       = "mode"
	keyReason     = "reason"
)

// Parking is where a callback step parks: its run, the attempt, how long it waits and the run its check-back asks for.
type Parking struct {
	RunID   string
	Attempt int
	Open    time.Duration
	Owner   checkback.Owner
}

// Park picks the step's waiting mode and, for callback, starts its call on its first model in background mode and
// gives the step waiting on it. It says false when the step runs live, recording why when it could have parked: the
// live path then makes its attempts, refusing a call the plan does not grant or the budget no longer covers as always.
func Park(ctx context.Context, m *modelcall.Models, step modelcall.Step, host modelcall.Host, p Parking) (
	store.StepResult, bool,
) {
	if m == nil || len(m.Table.Entries(step.Model)) == 0 {
		return store.StepResult{}, false
	}
	entry := m.Table.Entries(step.Model)[0]
	background, has := models.BackgroundOf(m.Callers[entry.Connection])
	if !picked(step, entry, has, host) {
		return store.StepResult{}, false
	}
	req := models.Request{
		Model: entry.Model, Prompt: m.Table.Prompt(step.Name), Input: step.Input, Schema: step.Schema,
		MaxTokens: entry.MaxTokens,
	}
	call := fmt.Sprintf("%s/callback/%d", step.Path, p.Attempt)
	if refusal := host.Reserve(call, entry.MostCost(req)); refusal != nil {
		return store.StepResult{}, false
	}
	id, started := background.Start(ctx, req, map[string]string{
		keyRun: p.RunID, keyStep: step.Path, keyAttempt: strconv.Itoa(p.Attempt), keyModel: entry.ID(),
	})
	if started.Outcome != models.OutcomePending || id == "" {
		host.Settle(call, nil, false)
		host.Emit(events.NameModelMode, map[string]any{
			keyMode: modelmode.Live, keyReason: "its background call did not start: " + started.Reason,
		})
		return store.StepResult{}, false
	}
	host.Emit(events.NameModelMode, map[string]any{keyMode: modelmode.Callback})
	return parked(p, step.Path, id, entry, call, host.Now()), true
}

// picked asks the switch and says whether the step parks on a callback, recording why a step that asked for callback,
// or could have taken it, runs live.
func picked(step modelcall.Step, entry models.Entry, has bool, host modelcall.Host) bool {
	choice := modelmode.Pick(modelmode.Ask{
		Override: step.Mode, Public: step.Stream, Waiting: step.Waiting, Background: has,
	})
	if choice.Mode == modelmode.Callback && granted(step, entry) {
		return true
	}
	if choice.Reason != "" && (has || step.Mode != "") {
		host.Emit(events.NameModelMode, map[string]any{keyMode: modelmode.Live, keyReason: choice.Reason})
	}
	return false
}

func granted(step modelcall.Step, entry models.Entry) bool {
	for _, connection := range step.Connections {
		if connection == entry.Connection+":read" {
			return true
		}
	}
	return false
}

// parked is the step waiting on its response: the slow tool's marker with the deadline, the response id, the
// connection and model it is fetched and priced through, and the call its reservation is settled under.
func parked(p Parking, path, id string, entry models.Entry, call string, now time.Time) store.StepResult {
	open := p.Open
	if open <= 0 {
		open = DefaultOpen
	}
	marker := slowtool.Marker(p.RunID, path, now.Add(open).Truncate(time.Second))
	marker[KeyResponse], marker[keyConnection], marker[keyModel], marker[keyCall] = id, entry.Connection, entry.ID(), call
	res := store.StepResult{
		Status: events.StatusWaiting, Attempt: p.Attempt, Awaiting: slowtool.Event(path, p.Attempt), Output: marker,
	}
	return checkback.Mark(res, p.Owner, Every, now)
}

// Saved is what a callback step keeps of its call: the response id, the connection and model, and the call id.
type Saved struct {
	Path       string
	Response   string
	Connection string
	Model      string
	Call       string
}

// Of reads what a waiting step saved of its callback call; false for any other step.
func Of(res store.StepResult) (Saved, bool) {
	marker, _ := res.Output.(map[string]any)
	id, _ := marker[KeyResponse].(string)
	if res.Status != events.StatusWaiting || id == "" {
		return Saved{}, false
	}
	connection, _ := marker[keyConnection].(string)
	model, _ := marker[keyModel].(string)
	call, _ := marker[keyCall].(string)
	path, _ := marker[keyStep].(string)
	return Saved{Path: path, Response: id, Connection: connection, Model: model, Call: call}, true
}
