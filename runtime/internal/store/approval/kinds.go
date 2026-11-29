package approval

import (
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/bind"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// endBeforeStart is the reason a change that leaves the end at or before the start is refused.
const endBeforeStart = "the end must be after the start"

// markedKind gives the plan's mark of a changeable field, and tells whether it is a mark these rules know. An unknown
// mark counts as none, so the field keeps the strict rules.
func markedKind(approval *store.Approval, name string) (string, bool) {
	kind := approval.ChangeKinds[name]
	return kind, kind == bind.KindText || bind.IsTimeKind(kind)
}

// checkKind holds a change to its field's mark: a text field takes any text, digits included, and a start or end field
// takes only a strict ISO 8601 date-time. A number, a list, an object or null is refused for every mark.
func checkKind(name, kind string, value any) error {
	text, isText := value.(string)
	if !isText {
		return fmt.Errorf("%w: %s is marked %s and takes text, not %v", store.ErrRaised, name, kind, value)
	}
	if bind.IsTimeKind(kind) && !bind.IsTime(text) {
		return fmt.Errorf("%w: %s is marked %s and takes a date-time such as 2026-11-24T10:00:00, not %q",
			store.ErrRaised, name, kind, text)
	}
	return nil
}

// checkOrder refuses a change that touches a start or end field and leaves the end at or before the start, laying the
// change over the values agreed so far and what was proposed.
func checkOrder(approval *store.Approval, change map[string]any) error {
	start, end, paired := bind.TimePair(approval.ChangeKinds)
	if !paired || !touches(change, start, end) {
		return nil
	}
	read := func(name string) any {
		if value, changed := change[name]; changed {
			return value
		}
		return currentValue(approval, name)
	}
	if bind.EndAfterStart(read(start), read(end)) {
		return nil
	}
	return fmt.Errorf("%w: %s", store.ErrRaised, endBeforeStart)
}

func touches(change map[string]any, names ...string) bool {
	for _, name := range names {
		if _, found := change[name]; found {
			return true
		}
	}
	return false
}
