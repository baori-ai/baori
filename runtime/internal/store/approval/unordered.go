package approval

import (
	"maps"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// Unordered lists, sorted, the fields an answer changed whose proposed value has no order to hold the change to: text
// with no digit, a boolean or null. Such a change passes the limit rule, so a later approval cannot trust a condition
// that read the value before it.
func Unordered(approval *store.Approval) []string {
	found := []string{}
	for _, name := range slices.Sorted(maps.Keys(approval.Agreed)) {
		baseline := proposedValue(approval, name)
		_, isNumber := number(baseline)
		text, isText := baseline.(string)
		if !isNumber && (!isText || !hasDigit(text)) {
			found = append(found, name)
		}
	}
	return found
}
