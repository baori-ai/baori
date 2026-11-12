package memory

import (
	"maps"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// KeptOps is how many recent operation ids a record keeps, so a retried write counts once.
const KeptOps = 8

// Write is one remember: the fields its .with gave, a nil value removing one; the fields it increments by one; and
// the fields whose given value is appended rather than set. Op is the operation id, the same on every retry.
// Untrusted names the fields whose value the flow line read from untrusted input.
type Write struct {
	Op        string
	Fields    map[string]any
	Increment []string
	Append    []string
	Untrusted []string
}

// Merge applies one write to the stored body, found or not, and says whether it changed anything. Plain fields are last
// write wins, null removes a field, an increment adds one, and an append adds items up to the shape's maximum, each
// dated by the guard's clock. A write whose operation id the record already keeps is a retry and changes nothing.
func Merge(stored wire.Body, found bool, write Write, shape Shape, by Writer) (wire.Body, bool) {
	if found && slices.Contains(stored.Envelope.Ops, write.Op) {
		return stored, false
	}
	fields := map[string]any{}
	envelope := wire.Envelope{}
	if found {
		fields = maps.Clone(stored.Fields)
		envelope = stored.Envelope
		envelope.Dates = maps.Clone(stored.Envelope.Dates)
	}
	for name, value := range write.Fields {
		if slices.Contains(write.Append, name) {
			continue
		}
		if value == nil {
			delete(fields, name)
			delete(envelope.Dates, name)
			continue
		}
		fields[name] = value
	}
	for _, name := range write.Increment {
		fields[name] = numberOf(current(fields, shape, name)) + 1
	}
	for _, name := range write.Append {
		envelope.Dates = appended(fields, envelope.Dates, appending{name: name, items: itemsOf(write.Fields[name])},
			shape, by.Now)
	}
	envelope.Ops = keptOps(envelope.Ops, write.Op)
	envelope.Trust = labelled(envelope.Trust, write)
	return wire.Body{Fields: fields, Envelope: stamped(envelope, by)}, true
}

// appending is the items one append adds to one list field.
type appending struct {
	name  string
	items []any
}

// appended adds items to a list field until the shape's maximum, dating each item it adds with the guard's clock.
func appended(fields map[string]any, dates map[string][]time.Time, add appending, shape Shape,
	now time.Time,
) map[string][]time.Time {
	list := itemsOf(current(fields, shape, add.name))
	limit, capped := shape.MaxItems[add.name]
	if dates == nil {
		dates = map[string][]time.Time{}
	}
	itemDates := slices.Clone(dates[add.name])
	for _, item := range add.items {
		if capped && len(list) >= limit {
			break
		}
		list = append(list, item)
		itemDates = append(itemDates, now.UTC())
	}
	fields[add.name] = list
	dates[add.name] = itemDates
	return dates
}

// current is a field's stored value, or the shape's default when the record has none.
func current(fields map[string]any, shape Shape, name string) any {
	if value, ok := fields[name]; ok {
		return value
	}
	return shape.Defaults[name]
}

func numberOf(value any) float64 {
	number, _ := value.(float64)
	return number
}

// itemsOf reads a value as a list of items: a list as it is, nothing as no items, anything else as one item.
func itemsOf(value any) []any {
	switch typed := value.(type) {
	case nil:
		return nil
	case []any:
		return slices.Clone(typed)
	default:
		return []any{typed}
	}
}

// keptOps adds an operation id and keeps only the last KeptOps.
func keptOps(ops []string, op string) []string {
	kept := append(slices.Clone(ops), op)
	if len(kept) > KeptOps {
		kept = kept[len(kept)-KeptOps:]
	}
	return kept
}
