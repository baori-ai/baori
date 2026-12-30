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
	namer, ok := w.driver.(drivers.PartNamer)
	if !ok {
		return did{}, drivers.ErrNotSupported
	}
	if _, err := w.driver.Remove(ctx, c.attachment.Ref()); err != nil {
		return did{}, err
	}
	parts, err := namer.KeptParts(ctx, c.attachment.Ref())
	if err != nil {
		return did{}, err
	}
	kept := make([]contract.GateUploadKeptPart, 0, len(parts))
	for _, part := range parts {
		if resourceName.MatchString(part.Name) {
			kept = append(kept, contract.GateUploadKeptPart{Kind: part.Kind, Name: part.Name})
		}
	}
	if w.gate.o.Attached.Forget(c.location, c.environment) != nil {
		return did{}, errNotForgotten
	}
	return did{result: &contract.GateUploadOperationResult{Kept: kept}}, nil
}

// keepFolders sets how many days run folders are kept, and answers the days in force, as a signed plan may keep them
// longer.
func keepFolders(ctx context.Context, w work) (did, error) {
	keeper, ok := w.driver.(drivers.FolderKeeper)
	values := w.asked.doc.Values
	if !ok || values == nil || values.RunFolderDays == nil {
		return did{}, drivers.ErrNotSupported
	}
	kept, err := keeper.KeepRunFolders(ctx, w.asked.attachment.Ref(), int(*values.RunFolderDays), w.who())
	days := int64(kept.InForce)
	return did{already: kept.Already, result: &contract.GateUploadOperationResult{RunFolderDays: &days}}, err
}

// operationCode is the refusal of an operation that did not go well.
func operationCode(err error) string {
	switch {
	case errors.Is(err, errNotForgotten):
		return chain.CodeStateNotWritable
	case errors.Is(err, drivers.ErrShorter):
		return chain.CodeGateCallerNotAllowed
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
