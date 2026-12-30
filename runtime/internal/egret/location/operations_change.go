package location

import (
	"context"
	"errors"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// errNotForgotten is an environment that was removed and is still on the gate's record.
var errNotForgotten = errors.New("location: the gate could not drop its record of a removed environment")

// remove takes away the running parts of an environment, names what stays, and drops the gate's record of it, so the
// same name can be attached again. A driver refuses it while runs are not finished.
func remove(ctx context.Context, w work) (did, error) {
	c := w.asked
	removed, err := w.driver.Remove(ctx, c.attachment.Ref())
	if err != nil {
		return did{}, err
	}
	kept := make([]contract.GateUploadKeptPart, 0, len(removed.Kept))
	for _, part := range removed.Kept {
		if resourceName.MatchString(part.Name) {
			kept = append(kept, contract.GateUploadKeptPart{Kind: part.Kind, Name: part.Name})
		}
	}
	if w.gate.o.Attached.Forget(c.location, c.environment) != nil {
		return did{}, errNotForgotten
	}
	return did{result: &contract.GateUploadOperationResult{Kept: kept}}, nil
}

// operationCode is the refusal of an operation that did not go well.
func operationCode(err error) string {
	switch {
	case errors.Is(err, errNotForgotten):
		return chain.CodeStateNotWritable
	case errors.As(err, new(*drivers.RunsWaitingError)):
		return chain.CodeGateRunsWaiting
	}
	return attachCode(err)
}

// explain adds to a refusal what a person needs to go on: the right that is missing, or how many runs wait since when.
func explain(refused *chain.Refused, err error) {
	var (
		lacks   *drivers.MissingRightError
		waiting *drivers.RunsWaitingError
	)
	switch {
	case errors.As(err, &lacks):
		refused.Sentence = lacksSentence(lacks.Right)
	case errors.As(err, &waiting):
		refused.WaitingRuns, refused.Oldest = waiting.Runs, waiting.Oldest
	}
}
