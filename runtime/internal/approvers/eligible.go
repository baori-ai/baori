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
// counts once whichever channel it answers through. The store's compare-and-set still decides the answer.
func Slot(approval store.Approval, who Identity, starter events.Actor) (string, error) {
	if starter.Name != "" && starter.Name == who.Name {
		return "", ErrStarter
	}
	if slices.ContainsFunc(approval.Answers, func(a store.Answer) bool { return a.By == who.Name }) {
		return "", store.ErrAlreadyAnswered
	}
	named := slices.DeleteFunc(slices.Clone(approval.Approvers), func(slot string) bool {
		return slot != who.Name && !slices.Contains(who.Roles, slot)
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
