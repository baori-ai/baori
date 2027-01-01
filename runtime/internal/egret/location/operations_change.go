package location

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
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

// choosePins does a person's choice for the waiting runs of one release. A run that stays is named, so the person can
// settle its write.
func choosePins(ctx context.Context, w work) (did, error) {
	chooser, ok := w.driver.(drivers.PinChooser)
	values := w.asked.doc.Values
	if !ok || values == nil || values.ReleaseDigest == nil || values.Choice == nil {
		return did{}, drivers.ErrNotSupported
	}
	choice := drivers.PinChoice{Release: string(*values.ReleaseDigest), Cancel: *values.Choice == gateevent.Cancel}
	chosen, err := chooser.ChoosePins(ctx, w.asked.attachment.Ref(), choice, w.who())
	if err != nil || !choice.Cancel {
		return did{already: chosen.Already}, err
	}
	ended := int64(chosen.Ended)
	result := &contract.GateUploadOperationResult{RunsEnded: &ended}
	if note := staysNote(chosen); note != "" {
		result.Note = &note
	}
	return did{partly: chosen.More, result: result}, nil
}

// mostNamed is how many runs that stay a note names, so it fits its 400 characters.
const mostNamed = 5

func staysNote(chosen drivers.PinsChosen) string {
	switch {
	case len(chosen.Stays) > 0:
		return fmt.Sprintf("%d runs stay, as a write of theirs has no known outcome: %s. Settle each in the console, then "+
			"cancel again.", len(chosen.Stays), strings.Join(chosen.Stays[:min(len(chosen.Stays), mostNamed)], ", "))
	case chosen.More:
		return "More waiting runs are left. Send the request again to cancel them."
	}
	return ""
}

// limitSentence says how many older releases hold runs that are not finished, how many runs and since when.
func limitSentence(limit *drivers.PinLimitError) string {
	return fmt.Sprintf("%d older releases have runs that are not finished, %d runs in all, the oldest since %s. "+
		"Finish or cancel the runs of one, or sign that it stays, then ask again. At most %d may be kept.", limit.Releases,
		limit.Runs, limit.Oldest, gateevent.MostOlder)
}

// operationCode is the refusal of an operation that did not go well.
func operationCode(err error) string {
	switch {
	case errors.Is(err, errNotForgotten), errors.Is(err, errNotKept):
		return chain.CodeStateNotWritable
	case errors.Is(err, drivers.ErrOldRelease):
		return chain.CodeGateRequestOld
	case errors.Is(err, drivers.ErrShorter):
		return chain.CodeGateCallerNotAllowed
	case errors.As(err, new(*drivers.PinLimitError)):
		return chain.CodeGatePinLimit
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
		limit   *drivers.PinLimitError
	)
	switch {
	case errors.As(err, &lacks):
		refused.Sentence = lacksSentence(lacks.Right)
	case errors.As(err, &waiting):
		refused.WaitingRuns, refused.Oldest = waiting.Runs, waiting.Oldest
	case errors.As(err, &limit):
		refused.WaitingRuns, refused.Oldest, refused.Sentence = limit.Runs, limit.Oldest, limitSentence(limit)
	}
}

// TellPulled tells the guard of each environment of a name, at every location that has one, that a person pulled a
// release, so none of its waiting runs goes on. A driver whose runs continue on the live release has nothing to tell.
func (o Options) TellPulled(ctx context.Context, environment, digest, person string) error {
	if o.Attached == nil {
		return nil
	}
	named, err := o.Attached.Named(environment)
	if err != nil {
		return err
	}
	asked, failed := drivers.Asked{Kind: string(SignerPerson), Person: person, At: o.Now()}, []error{}
	for _, one := range named {
		driver, err := o.driverFor(ctx, Place{Location: one.Location, Account: one.Account, Region: one.Region})
		if err != nil {
			failed = append(failed, err)
			continue
		}
		if puller, ok := driver.(drivers.ReleasePuller); ok {
			failed = append(failed, puller.PullRelease(ctx, one.Ref(), digest, asked))
		}
	}
	return errors.Join(failed...)
}
