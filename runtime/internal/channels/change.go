package channels

import (
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/bind"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// The field-level sentences of a submitted change.
const (
	notChangeable = "This field cannot be changed here."
	notANumber    = "Give a number, such as 120."
	outOfRange    = "Give a number between zero and what was proposed."
	notATime      = "Give a time, such as 2026-11-24T10:00:00."
	endNotAfter   = "The end must be after the start."
	ranOut        = "The time to answer ran out, so this change was not sent."
)

// checkSubmit reads a submitted change against exactly the fields the approval lets a person change, each read as the
// type of its proposed value and a number held between zero and it, whatever the form showed. A press that is no
// submit has no change. A field the plan marks start or end takes only a date-time, and a change touching either must
// leave the end after the start. Problems are by field, for the form to show beside each one.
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
	if len(problems) == 0 {
		overlapProblem(approval, change, problems)
	}
	if len(problems) == 0 {
		orderProblem(approval, change, problems)
	}
	return change, problems
}

// overlapProblem refuses a change naming a field and a field inside it, by itself or with a change agreed before, on
// the inner field: the guard would refuse it as not changeable.
func overlapProblem(approval store.Approval, change map[string]any, problems map[string]string) {
	names := slices.AppendSeq(slices.Collect(maps.Keys(change)), maps.Keys(approval.Agreed))
	if parent, child, found := bind.Overlap(names); found {
		if _, inChange := change[child]; inChange {
			problems[child] = notChangeable
			return
		}
		problems[parent] = notChangeable
	}
}

// orderProblem lays the change over the values agreed so far and what was proposed, and puts the end-after-start
// sentence on the end field when the end is at or before the start.
func orderProblem(approval store.Approval, change map[string]any, problems map[string]string) {
	start, end, paired := bind.TimePair(approval.ChangeKinds)
	_, movesStart := change[start]
	_, movesEnd := change[end]
	if !paired || (!movesStart && !movesEnd) {
		return
	}
	read := func(name string) any {
		if value, changed := change[name]; changed {
			return value
		}
		if agreed, found := approval.Agreed[name]; found {
			return agreed
		}
		value, _ := proposedOf(approval, name)
		return value
	}
	if !bind.EndAfterStart(read(start), read(end)) {
		problems[end] = endNotAfter
	}
}

// proposedOf reads a change name in what was proposed, then in what is shown, by its literal key or dotted path.
func proposedOf(approval store.Approval, name string) (any, bool) {
	if value, found := bind.At(approval.Proposed, name); found {
		return value, true
	}
	return bind.At(approval.Shows, name)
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

// markedValue reads a field the plan marks: text as it is, and a start or end only as a strict date-time in the form
// of the proposed value, so a time proposed with no offset takes none.
func markedValue(kind, text string, proposed any) (any, string) {
	if bind.IsTimeKind(kind) && !bind.SameTimeForm(proposed, text) {
		return nil, notATime
	}
	return text, ""
}

func valueOf(approval store.Approval, name, text string) (any, string) {
	if !slices.Contains(approval.CanChange, name) {
		return nil, notChangeable
	}
	proposed, found := proposedOf(approval, name)
	if !found && strings.Contains(name, ".") {
		return nil, notChangeable
	}
	if kind := approval.ChangeKinds[name]; kind == bind.KindText || bind.IsTimeKind(kind) {
		return markedValue(kind, text, proposed)
	}
	return plainValue(proposed, text)
}

// plainValue reads an unmarked field as the type of its proposed value: a number held between zero and it, and text
// over anything else.
func plainValue(proposed any, text string) (any, string) {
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
