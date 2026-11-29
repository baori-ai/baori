// Package waitdue ends a parked waitFor step whose deadline passed, once, against the arrival of its event: the
// deadline the step keeps, the keyed wait-deadline wake armed for it, the one store claim a deadline and an arrival
// race for, and the refusal of an event that came after its step ended. The engine gives it a loaded run through a
// narrow interface.
package waitdue

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/earlyevent"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// ErrExpired refuses a targeted event whose waitFor step stopped waiting because its deadline passed. It changes
// nothing, and the event is not held for later.
var ErrExpired = errors.New("the step this event was for stopped waiting when its deadline passed; " +
	"start a new run to send it again")

// ErrSettled refuses a targeted event whose waitFor step another event already settled. It changes nothing, and the
// event is not held for later.
var ErrSettled = errors.New("another event already settled the step this event was for; " +
	"there is nothing to send it to")

// Claimer is the store's once-only claim a deadline and an arrival race for.
type Claimer interface {
	ClaimUnique(tool string, key []string, opID string) (bool, error)
}

// IsLate tells whether an error refuses a targeted event that came after its waitFor step ended.
func IsLate(err error) bool {
	return errors.Is(err, ErrExpired) || errors.Is(err, ErrSettled)
}

// NotLate drops the refusal of a late event, which a queued delivery has no caller to give to and changes nothing.
func NotLate(err error) error {
	if IsLate(err) {
		return nil
	}
	return err
}

// Parked is the result of a waitFor step that parks for its event. A step whose plan states a within keeps its
// deadline, now plus within, in its output marker: an additive field a step parked before keeps empty, so it never
// expires.
func Parked(step *plan.Step, now time.Time) store.StepResult {
	parked := store.StepResult{Status: events.StatusWaiting, Attempt: 1, Awaiting: step.Event}
	if step.Within.Value > 0 {
		parked.Output = map[string]any{stepplan.WaitDeadlineKey: now.Add(step.Within.Value).UTC().Format(time.RFC3339)}
	}
	return parked
}

// DeadlineOf gives the deadline a parked waitFor step keeps; false for any other step, a slow step's ticket, and a
// waitFor step parked with no deadline.
func DeadlineOf(res store.StepResult) (time.Time, bool) {
	if res.Status != events.StatusWaiting || res.Awaiting == "" ||
		strings.HasPrefix(res.Awaiting, earlyevent.TicketPrefix) {
		return time.Time{}, false
	}
	marker, isMap := res.Output.(map[string]any)
	text, isText := marker[stepplan.WaitDeadlineKey].(string)
	if !isMap || !isText {
		return time.Time{}, false
	}
	deadline, err := time.Parse(time.RFC3339, text)
	return deadline, err == nil
}

// Expired is the result of a waitFor step whose deadline passed with no event: failed and marked expired, so its
// otherwise decides what happens next, with an error naming the code, the event, the within and the deadline.
func Expired(step *plan.Step, res store.StepResult, deadline time.Time) store.StepResult {
	expired := res
	expired.Status = events.StatusFailed
	expired.Awaiting, expired.Output, expired.Expired = "", nil, true
	expired.Error = stepplan.CodeWaitExpired + ": no event " + step.Event + " within " + step.Within.Text + ", by " +
		deadline.UTC().Format(time.RFC3339)
	return expired
}

// HandOverText is what the team is told when a waitFor step's otherwise hands the run over at its deadline; false
// when the otherwise hands nothing over.
func HandOverText(step *plan.Step, runID, agent, title string, deadline time.Time) (string, bool) {
	action := step.Otherwise
	if action == nil || action.Action != plan.ActionHandOver || action.To == "" {
		return "", false
	}
	return fmt.Sprintf("Run %s of %s is handed to %s: the step %s got no event %s by %s.", runID, agent, action.To,
		title, step.Event, deadline.UTC().Format(time.RFC3339)), true
}

// WakeAt is the wait-deadline wake of a parked attempt; a run id that cannot name one gives a wake with no name, which
// arming logs and skips.
func WakeAt(runID string, res store.StepResult, deadline time.Time) wakes.Wake {
	wake, err := wakes.ForWaitDeadline(wakes.StepKey{Run: runID, Path: res.Path, Attempt: res.Attempt}, deadline)
	if err != nil {
		return wakes.Wake{At: deadline}
	}
	return wake
}

// claimKey is the key one parked waitFor attempt is settled under, once, by its deadline or by one arrival.
func claimKey(runID, path string, attempt int) []string {
	return []string{runID, path, strconv.Itoa(attempt)}
}

// Claim takes a parked waitFor attempt for an arriving event in the one store.ClaimUnique write its deadline races. A
// loser is refused: expired when the deadline holds the claim, settled when another arrival does. The holder comes
// from the delivery itself, so a retry of the same event whose first try claimed but did not save wins again and
// finishes the save. A step that is not a waitFor step claims nothing.
func Claim(claims Claimer, attempt wakes.StepKey, step *plan.Step, d earlyevent.Delivery) error {
	if step.Kind != plan.KindWaitFor {
		return nil
	}
	key := claimKey(attempt.Run, attempt.Path, attempt.Attempt)
	won, err := claims.ClaimUnique(stepplan.WaitClaimTool, key, arrivalHolder(key, d))
	if err != nil || won {
		return err
	}
	deadline, err := claims.ClaimUnique(stepplan.WaitClaimTool, key, stepplan.WaitDeadlineHolder)
	if err != nil {
		return err
	}
	if deadline {
		return fmt.Errorf("run %s: %w", attempt.Run, ErrExpired)
	}
	return fmt.Errorf("run %s: %w", attempt.Run, ErrSettled)
}

// arrivalHolder is the operation id an arriving event claims a waitFor attempt with: a hash of the attempt's claim key
// and of the delivery (event, sender, payload and the held row it gives), the same for every retry of one delivery.
func arrivalHolder(key []string, d earlyevent.Delivery) string {
	payload, _ := json.Marshal(d.Payload)
	took := ""
	if d.Took != nil {
		took = d.Took.Path + "\x00" + strconv.Itoa(d.Took.Attempt)
	}
	parts := append(slices.Clone(key), d.Event, d.Source, string(payload), took)
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return stepplan.WaitArrivalPrefix + hex.EncodeToString(sum[:16])
}
