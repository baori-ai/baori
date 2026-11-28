package engine

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// claimArrival takes a parked waitFor attempt for an arriving event in the one store.ClaimUnique write its deadline
// races. A loser is refused: expired when the deadline holds the claim, settled when another arrival does. The holder
// comes from the delivery itself, so a retry of the same event whose first try claimed but did not save wins again
// and finishes the save.
func (r *runner) claimArrival(a at, res store.StepResult, d Delivery) error {
	if a.step.Kind != plan.KindWaitFor {
		return nil
	}
	key := waitClaimKey(r.run.ID, a.path, res.Attempt)
	claims := r.e.options.Store
	won, err := claims.ClaimUnique(stepplan.WaitClaimTool, key, arrivalHolder(key, d))
	if err != nil || won {
		return err
	}
	deadline, err := claims.ClaimUnique(stepplan.WaitClaimTool, key, stepplan.WaitDeadlineHolder)
	if err != nil {
		return err
	}
	if deadline {
		return fmt.Errorf("run %s: %w", r.run.ID, ErrWaitExpired)
	}
	return fmt.Errorf("run %s: %w", r.run.ID, ErrWaitSettled)
}

// arrivalHolder is the operation id an arriving event claims a waitFor attempt with: a hash of the attempt's claim key
// and of the delivery (event, sender, payload and the held row it gives), the same for every retry of one delivery.
func arrivalHolder(key []string, d Delivery) string {
	payload, _ := json.Marshal(d.Payload)
	took := ""
	if d.Took != nil {
		took = d.Took.Path + "\x00" + strconv.Itoa(d.Took.Attempt)
	}
	parts := append(slices.Clone(key), d.Event, d.Source, string(payload), took)
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return stepplan.WaitArrivalPrefix + hex.EncodeToString(sum[:16])
}

// cancelDeadline cancels the wait-deadline wake of a waitFor attempt an event settled, through the scheduler that
// armed it; a wake left armed finds the step ended and changes nothing.
func (r *runner) cancelDeadline(res store.StepResult) {
	deadline, ok := waitDeadlineOf(res)
	scheduler := cmp.Or(r.e.options.WaitDeadlines, r.e.options.Wakes)
	if !ok || scheduler == nil {
		return
	}
	wake := wakeAt(r.run.ID, res, deadline)
	runID := r.run.ID
	r.e.spawn(func(ctx context.Context) {
		r.e.failedLater(runID, "a wait-deadline wake could not be cancelled", scheduler.Cancel(ctx, wake))
	})
}

// waitClaimKey is the key one parked waitFor attempt is settled under, once, by its deadline or by one arrival.
func waitClaimKey(runID, path string, attempt int) []string {
	return []string{runID, path, strconv.Itoa(attempt)}
}
