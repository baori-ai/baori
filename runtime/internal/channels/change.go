package channels

import (
	"math"
	"slices"
	"strconv"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// The field-level sentences of a submitted change.
const (
	notChangeable = "This field cannot be changed here."
	notANumber    = "Give a number, such as 120."
	outOfRange    = "Give a number between zero and what was proposed."
	ranOut        = "The time to answer ran out, so this change was not sent."
)

// checkSubmit reads a submitted change against exactly the fields the approval lets a person change, each read as the
// type of its proposed value and a number held between zero and it, whatever the form showed. A press that is no
// submit has no change. Problems are by field, for the form to show beside each one.
func (d *Desk) checkSubmit(press Press) (map[string]any, map[string]string) {
	if press.Kind != PressSubmit {
		return nil, nil
	}
	approval, err := d.service.options.Store.Approval(press.Approval)
	if err != nil || approval.Status != store.ApprovalPending || d.pastDeadline(approval) {
		return nil, map[string]string{firstField(press): ranOut}
	}
	change, problems := map[string]any{}, map[string]string{}
	for name, text := range press.Change {
		value, problem := valueOf(approval, name, text)
		if problem != "" {
			problems[name] = problem
			continue
		}
		change[name] = value
	}
	return change, problems
}

func (d *Desk) pastDeadline(approval store.Approval) bool {
	return !approval.ExpiresAt.IsZero() && !d.service.options.Clock.Now().Before(approval.ExpiresAt)
}

func firstField(press Press) string {
	names := make([]string, 0, len(press.Change))
	for name := range press.Change {
		names = append(names, name)
	}
	slices.Sort(names)
	if len(names) == 0 {
		return "value"
	}
	return names[0]
}

func valueOf(approval store.Approval, name, text string) (any, string) {
	if !slices.Contains(approval.CanChange, name) {
		return nil, notChangeable
	}
	proposed, found := approval.Proposed[name]
	if !found {
		proposed = approval.Shows[name]
	}
	limit, isNumber := number(proposed)
	if !isNumber {
		return text, ""
	}
	got, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(got) || math.IsInf(got, 0) {
		return nil, notANumber
	}
	if got < min(0, limit) || got > max(0, limit) {
		return nil, outOfRange
	}
	return got, ""
}
