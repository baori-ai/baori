// Package handover words what the hand-over of a gate or a failed step tells its team: the sentence, where its outbox
// message goes, and on which channel connections each of the team's people is told. It also reads the reason a stopped
// run's outcome holds.
package handover

import (
	"fmt"
	"maps"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Channel is the outbox channel a hand-over goes to when its action names no via.
const Channel = "team"

// Text is the sentence a hand-over says, naming the run, the agent, the team and the gate.
func Text(runID, agent, team, gate string) string {
	return fmt.Sprintf("Run %s of %s is handed to %s: the gate %s did not hold.", runID, agent, team, gate)
}

// Expired is the sentence a hand-over says when a slow tool step got no answer by its ticket deadline, naming the run,
// the agent, the team, the step and the deadline.
func Expired(runID, agent, team, step, deadline string) string {
	return fmt.Sprintf("Run %s of %s is handed to %s: the slow tool step %s got no answer by %s.",
		runID, agent, team, step, deadline)
}

// Ended is a failed step's hand-over: whose run it is, and the step's name.
type Ended struct {
	Run   string
	Agent string
	Title string
}

// Failed is the sentence the team of a failed step's line is told, once: false when the line hands nothing over, when
// the step did not fail on its own, and when the saved result says the team was told already. It names no error, since
// an error may hold what the run read.
func Failed(step *plan.Step, res store.StepResult, of Ended) (string, bool) {
	action := step.Otherwise
	if action == nil || action.Action != plan.ActionHandOver || action.To == "" || res.HandedOver || res.CutOff {
		return "", false
	}
	if step.Slow && res.Expired {
		return Expired(of.Run, of.Agent, action.To, of.Title, slowtool.ExpiredBy(res)), true
	}
	return fmt.Sprintf("Run %s of %s is handed to %s: the step %s failed.", of.Run, of.Agent, action.To, of.Title), true
}

// Reason is why a run stopped, as .orStop on the line of the step that stopped it says; empty when it says none, and
// when the step stopped for something else than what the line is about, as a person declining an approval.
func Reason(step *plan.Step, res store.StepResult) string {
	if step == nil || step.Otherwise == nil {
		return ""
	}
	reason := step.Otherwise.Reason
	if step.Kind != plan.KindGate && res.Status != events.StatusFailed && res.Error != reason {
		return ""
	}
	return reason
}

// Outbox is where the outbox message goes: the via the action names, or the team on the team channel.
func Outbox(via map[string]any, team string) map[string]any {
	if len(via) == 0 {
		return map[string]any{Channel: team}
	}
	return via
}

// People gives, for each person holding the team's role in name order, the via that tells them: their user id on
// each channel connection.
func People(holders map[string]map[string]string) []map[string]any {
	vias := []map[string]any{}
	for _, name := range slices.Sorted(maps.Keys(holders)) {
		via := map[string]any{}
		for connection, user := range holders[name] {
			via[connection] = user
		}
		vias = append(vias, via)
	}
	return vias
}

// OutboxOnly leaves out of a via the keys that name an approval channel's connection: those show a card there
// instead, so they are no outbox target.
func OutboxOnly(via map[string]any, holds func(string) bool) map[string]any {
	kept := map[string]any{}
	for key, to := range via {
		if !holds(key) {
			kept[key] = to
		}
	}
	return kept
}
