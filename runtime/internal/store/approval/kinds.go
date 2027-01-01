package approval

import (
	"bytes"
	"encoding/json"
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
// takes only a strict ISO 8601 date-time in the form of the proposed value, with no offset when that has none and with
// one when it has one. A number, a list, an object or null is refused for every mark.
func checkKind(name, kind string, value, proposed any) error {
	text, isText := value.(string)
	if !isText {
		return fmt.Errorf("%w: %s is marked %s and takes text, not %s", store.ErrRaised, name, kind, asJSON(value))
	}
	if bind.IsTimeKind(kind) && !bind.SameTimeForm(proposed, text) {
		return fmt.Errorf("%w: %s is marked %s and takes a date-time in the form proposed, such as %s, not %q",
			store.ErrRaised, name, kind, timeExample(proposed), text)
	}
	return nil
}

// asJSON writes a value the way the person sent it, for a refusal. A value JSON cannot hold is named as that.
func asJSON(value any) string {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if encoder.Encode(value) != nil {
		return "a value that is not JSON"
	}
	return string(bytes.TrimSpace(out.Bytes()))
}

// timeExample is the proposed date-time when there is one, so the refusal shows the form to give, and a local one if
// not.
func timeExample(proposed any) string {
	if text, isText := proposed.(string); isText && bind.IsTime(text) {
		return text
	}
	return "2026-11-24T10:00:00"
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
