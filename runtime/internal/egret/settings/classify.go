package settings

import (
	"encoding/json"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/contract"
)

// The classes a change of one setting takes, computed from its declared change rule and never judged.
const (
	ClassNarrowing  = "narrowing"
	ClassWidening   = "widening"
	ClassEquivalent = "equivalent"
	ClassUnknown    = "unknown"
)

// NeedsOwner says whether a class needs the owner's signature: widening, and unknown, which is treated as widening.
func NeedsOwner(class string) bool {
	return class == ClassWidening || class == ClassUnknown
}

// Classed is a class, or a refusal that never classes the change.
type Classed struct {
	Class   string
	Refusal *Refusal
}

// undeclared is the refusal of a key the table does not declare.
func undeclared(key string) *Refusal {
	return &Refusal{CodeUndeclared, key + " is not a declared setting; set only a setting of the settings table."}
}

// bySet classes a change of a role set: only gaining is widening, only losing narrowing, anything else unknown.
func bySet(from, to []string) string {
	if containsAll(to, from) {
		return ClassWidening
	}
	if containsAll(from, to) {
		return ClassNarrowing
	}
	return ClassUnknown
}

// byRule classes a change of two values of one setting by its declaration's change rule.
func byRule(declaration Declaration, from, to any) string {
	rule := declaration.Change
	switch {
	case rule == wordLabel || sameValue(declaration, from, to):
		return ClassEquivalent
	case rule == changeMore:
		return bySet(stringsOf(from), stringsOf(to))
	case rule == changeUnknown:
		return ClassUnknown
	}
	before, beforeOK := measureOf(declaration, from)
	after, afterOK := measureOf(declaration, to)
	higher := beforeOK && afterOK && after > before
	higherIsWider := rule == changeWider || rule == "on-is-wider"
	if higher == higherIsWider {
		return ClassWidening
	}
	return ClassNarrowing
}

// targetName is a target as a sentence names it.
func targetName(target *string) string {
	if target == nil {
		return "undefined"
	}
	return *target
}

// pairProblem refuses two values of two targets, or money in two currencies.
func pairProblem(declaration Declaration, from, to contract.SettingValue) *Refusal {
	name := declaration.Name
	if targetName(from.Target) != targetName(to.Target) || (from.Target == nil) != (to.Target == nil) {
		return &Refusal{CodeWrongTarget, name + " is compared for " + targetName(from.Target) + " and " +
			targetName(to.Target) + "; compare values of one target."}
	}
	if declaration.Type != typeMoney {
		return nil
	}
	a, b := currencyOf(from), currencyOf(to)
	if a == b {
		return nil
	}
	return &Refusal{CodeCurrencyDiffers, name + " is in " + a + " and " + b + ", which are never compared; keep the " +
		"code version's currency, or ship a code version in " + b + "."}
}

// currencyOf is the currency of a money value.
func currencyOf(value contract.SettingValue) string {
	var money contract.Money
	_ = json.Unmarshal(value.Value, &money)
	return money.Currency
}

// ClassifyChange classes one change of one setting from its declaration's change rule. A missing old or new value is
// the framework's starting value when the declaration names one; with none the change is unknown, never equivalent.
// An undeclared key, a value that does not fit its declaration, two targets, or money in two currencies is refused
// and never classed.
func ClassifyChange(declaration *Declaration, old, next *contract.SettingValue) Classed {
	one := firstOf(next, old)
	if declaration == nil {
		key := ""
		if one != nil {
			key = string(one.Key)
		}
		return Classed{Refusal: undeclared(key)}
	}
	if problem := firstProblem(*declaration, old, next); problem != nil {
		return Classed{Refusal: problem}
	}
	var target *string
	if one != nil {
		target = one.Target
	}
	from, to := orStart(*declaration, target, old), orStart(*declaration, target, next)
	if from == nil || to == nil {
		return Classed{Class: ClassUnknown}
	}
	if problem := pairProblem(*declaration, *from, *to); problem != nil {
		return Classed{Refusal: problem}
	}
	return Classed{Class: byRule(*declaration, decoded(from.Value), decoded(to.Value))}
}

// firstProblem is the first refusal of the values that are present, or nil.
func firstProblem(declaration Declaration, values ...*contract.SettingValue) *Refusal {
	for _, value := range values {
		if value == nil {
			continue
		}
		if problem := valueProblem(declaration, *value); problem != nil {
			return problem
		}
	}
	return nil
}

// orStart is the value, or the framework's starting value for the target when the value is missing, or nil.
func orStart(declaration Declaration, target *string, value *contract.SettingValue) *contract.SettingValue {
	if value != nil {
		return value
	}
	if start, started := frameworkStart(declaration, target); started {
		return &start
	}
	return nil
}

func firstOf(values ...*contract.SettingValue) *contract.SettingValue {
	for _, one := range values {
		if one != nil {
			return one
		}
	}
	return nil
}

// ChangeRow is one changed setting of a config change, as Egret shows it: 'Budget per month: 50 to 80 (wider)'.
type ChangeRow struct {
	Key    string
	Target *string
	Old    json.RawMessage
	New    json.RawMessage
	Class  string
}

// ConfigChange is the changed settings of a config change and its overall class, the widest of its rows, or a refusal.
type ConfigChange struct {
	Rows       []ChangeRow
	Class      string
	NeedsOwner bool
	Refusal    *Refusal
}

// widest orders the classes from the narrowest to the widest.
var widest = []string{ClassEquivalent, ClassNarrowing, ClassUnknown, ClassWidening} //nolint:gochecknoglobals // fixed

// indexed is a version's values by key and target, in first-seen order.
type indexed struct {
	order  []string
	values map[string]contract.SettingValue
}

func indexOf(values []contract.SettingValue, samples *indexed) (indexed, *Refusal) {
	found := indexed{values: map[string]contract.SettingValue{}}
	for _, value := range values {
		id := idOf(value)
		if _, twice := found.values[id]; twice {
			return found, &Refusal{CodeDuplicate, string(value.Key) + " is set twice for one target; set it once."}
		}
		found.values[id] = value
		found.order = append(found.order, id)
		if _, seen := samples.values[id]; !seen {
			samples.values[id] = value
			samples.order = append(samples.order, id)
		}
	}
	return found, nil
}

// lookup gives a pointer to a copy of a value held under id, or nil.
func (i indexed) lookup(id string) *contract.SettingValue {
	value, ok := i.values[id]
	if !ok {
		return nil
	}
	return &value
}

// rowOf is the row of one setting, nil when its value did not change, or a refusal.
func rowOf(sample contract.SettingValue, start, old, now *contract.SettingValue) (*ChangeRow, *Refusal) {
	declaration, ok := DeclarationOf(string(sample.Key))
	if !ok {
		return nil, undeclared(string(sample.Key))
	}
	base := orStart(declaration, sample.Target, start)
	from, to := old, now
	if from == nil {
		from = base
	}
	if to == nil {
		to = base
	}
	classed := ClassifyChange(&declaration, from, to)
	if classed.Refusal != nil {
		return nil, classed.Refusal
	}
	if from != nil && to != nil && sameValue(declaration, decoded(from.Value), decoded(to.Value)) {
		return nil, nil
	}
	return &ChangeRow{
		Key: string(sample.Key), Target: sample.Target, Old: valueOf(from), New: valueOf(to), Class: classed.Class,
	}, nil
}

// valueOf is the raw value of a setting, or nil when it is missing.
func valueOf(value *contract.SettingValue) json.RawMessage {
	if value == nil {
		return nil
	}
	return value.Value
}

// ClassifyConfigChange classes the change from one config version to the next. Without a previous version (nil), and
// for a key left out of either, the value is the code version's starting value. It gives one row per changed setting
// and the widest class.
func ClassifyConfigChange(previous, next, starting []contract.SettingValue) ConfigChange {
	samples := indexed{values: map[string]contract.SettingValue{}}
	olds, refusal := indexOf(previous, &samples)
	if refusal != nil {
		return ConfigChange{Refusal: refusal}
	}
	news, refusal := indexOf(next, &samples)
	if refusal != nil {
		return ConfigChange{Refusal: refusal}
	}
	starts, refusal := indexOf(starting, &indexed{values: map[string]contract.SettingValue{}})
	if refusal != nil {
		return ConfigChange{Refusal: refusal}
	}
	change := ConfigChange{Class: ClassEquivalent}
	for _, id := range samples.order {
		row, refusal := rowOf(samples.values[id], starts.lookup(id), olds.lookup(id), news.lookup(id))
		if refusal != nil {
			return ConfigChange{Refusal: refusal}
		}
		if row == nil {
			continue
		}
		change.Rows = append(change.Rows, *row)
		if slices.Index(widest, row.Class) > slices.Index(widest, change.Class) {
			change.Class = row.Class
		}
	}
	change.NeedsOwner = NeedsOwner(change.Class)
	return change
}
