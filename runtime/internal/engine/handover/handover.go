// Package handover words what a gate's hand-over tells its team: the sentence, where its outbox message goes, and on
// which channel connections each of the team's people is told.
package handover

import (
	"fmt"
	"maps"
	"slices"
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
