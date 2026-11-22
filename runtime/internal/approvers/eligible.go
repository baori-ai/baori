package approvers

import (
	"errors"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// The refusals of a verified identity before the store is asked.
var (
	ErrIneligible = errors.New("no open approver slot is named for this identity or its roles")
	ErrStarter    = errors.New("the run's own starter may not approve it")
)

// Slot picks the approval slot a verified identity answers: the first one named for it or one of its roles that no
// earlier answer took. The run's own starter is refused, and an identity that already answered is told so, so it
// counts once whichever channel it answers through. A wanted slot narrows the pick to it; one the approval does not
// hold is left for the store to refuse. The store's compare-and-set still decides the answer. An owner or approver of
// a lesson approval holds its approve-lessons slot (ForLessons).
func Slot(approval store.Approval, who Identity, starter events.Actor, wanted string) (string, error) {
	who = ForLessons(approval, who)
	if starter.Name != "" && starter.Name == who.Name {
		return "", ErrStarter
	}
	if slices.ContainsFunc(approval.Answers, func(a store.Answer) bool { return a.By == who.Name }) {
		return "", store.ErrAlreadyAnswered
	}
	if len(approval.Approvers) == 0 || wanted != "" && !slices.Contains(approval.Approvers, wanted) {
		return wanted, nil
	}
	return openFor(approval, who, wanted)
}

func openFor(approval store.Approval, who Identity, wanted string) (string, error) {
	named := slices.DeleteFunc(slices.Clone(approval.Approvers), func(slot string) bool {
		return slot != who.Name && !slices.Contains(who.Roles, slot) || wanted != "" && slot != wanted
	})
	if len(named) == 0 {
		return "", ErrIneligible
	}
	for _, slot := range named {
		if !slices.ContainsFunc(approval.Answers, func(a store.Answer) bool { return a.Slot == slot }) {
			return slot, nil
		}
	}
	return "", store.ErrAlreadyAnswered
}
