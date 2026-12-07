package settings

import (
	"encoding/json"
	"regexp"
	"strconv"
	"sync"
	"unicode/utf16"

	"github.com/baori-ai/baori/runtime/internal/contract"
)

// Refusal is a stable code beside one sentence that names the setting and the fix.
type Refusal struct {
	Code     string
	Sentence string
}

// The refusal codes the settings functions share with packages/contract/src/settings/declarations.ts.
const (
	CodeUndeclared      = "undeclared-setting"
	CodeOtherSetting    = "other-setting"
	CodeWrongType       = "wrong-type"
	CodeWrongTarget     = "wrong-target"
	CodeHostNotExact    = "host-not-exact"
	CodeOutOfBounds     = "out-of-bounds"
	CodeCurrencyDiffers = "currency-differs"
	CodeDuplicate       = "duplicate-setting"
)

// decoded is a raw value as JSON reads it: bool, float64, string, []any or map[string]any; nil when it does not read.
func decoded(raw json.RawMessage) any {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return nil
	}
	return value
}

var durationPattern = regexp.MustCompile(`^[0-9]{1,9}[smhdw]$`)

// durationSeconds is the length of a duration such as 90s, 1h or 2d in seconds, or false when it is not a duration.
func durationSeconds(text string) (float64, bool) {
	if !durationPattern.MatchString(text) {
		return 0, false
	}
	count, err := strconv.ParseFloat(text[:len(text)-1], 64)
	per := map[byte]float64{'s': 1, 'm': 60, 'h': 3600, 'd': 86400, 'w': 604800}[text[len(text)-1]]
	return count * per, err == nil
}

// measureOf is a value as a number in its declaration's unit, the one quantity its bounds count, or false when it has
// no such number.
func measureOf(declaration Declaration, value any) (float64, bool) {
	switch declaration.Unit {
	case unitOnOff:
		on, ok := value.(bool)
		if on {
			return 1, ok
		}
		return 0, ok
	case unitMinor:
		money, ok := value.(map[string]any)
		if !ok {
			return 0, false
		}
		amount, ok := money["amount_minor"].(float64)
		return amount, ok
	case unitSeconds:
		text, ok := value.(string)
		if !ok {
			return 0, false
		}
		return durationSeconds(text)
	case unitRoles:
		list, ok := value.([]any)
		return float64(len(list)), ok
	case unitChars:
		text, ok := value.(string)
		return float64(len(utf16.Encode([]rune(text)))), ok
	default:
		number, ok := value.(float64)
		return number, ok
	}
}

var hostExact = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*$`)

// targetProblem refuses a target the declaration does not take.
func targetProblem(declaration Declaration, target *string) *Refusal {
	name, kind := declaration.Name, declaration.Target
	if target == nil {
		if kind == targetAgent {
			return nil
		}
		return &Refusal{CodeWrongTarget, name + " is set for one " + kind + "; name the " + kind + " as its target."}
	}
	if kind == targetAgent {
		return &Refusal{CodeWrongTarget, name + " is set for the whole agent; leave the target out."}
	}
	if kind == targetHost && !hostExact.MatchString(*target) {
		return &Refusal{
			CodeHostNotExact, name + " " + *target + " is not an exact host; name the declared candidate host in " +
				"lower case, without a wildcard.",
		}
	}
	return nil
}

// valueProblem checks one value against its declaration: the same key, the declared type and target, and a measure
// inside the inclusive bounds. It gives a refusal, or nil when the value fits its declaration.
func valueProblem(declaration Declaration, value contract.SettingValue) *Refusal {
	name := declaration.Name
	if string(value.Key) != declaration.Key {
		return &Refusal{
			CodeOtherSetting, "The value is for " + string(value.Key) + ", not " + name + "; compare values of one setting.",
		}
	}
	measure, ok := 0.0, false
	if string(value.Type) == declaration.Type {
		measure, ok = measureOf(declaration, decoded(value.Value))
	}
	if !ok {
		return &Refusal{CodeWrongType, name + " takes a " + declaration.Type + " value; write the value as a " +
			declaration.Type + "."}
	}
	if measure < float64(declaration.Bounds.Min) || measure > float64(declaration.Bounds.Max) {
		return &Refusal{CodeOutOfBounds, name + " must lie between " + strconv.FormatInt(declaration.Bounds.Min, 10) +
			" and " + strconv.FormatInt(declaration.Bounds.Max, 10) + " " + declaration.Unit + "; " +
			strconv.FormatFloat(measure, 'f', -1, 64) + " is outside, so set a value within them."}
	}
	if !shapeFits(value) {
		return &Refusal{CodeWrongType, name + " is not written in the " + declaration.Type + " shape; write it as " +
			"its type names."}
	}
	return targetProblem(declaration, value.Target)
}

// checker is the writer contract checker, compiled once; checking takes a lock, as the compiler behind it is not safe
// for use by many callers at once.
var (
	checker = sync.OnceValues(func() (*contract.Checker, error) { //nolint:gochecknoglobals // compiled once
		return contract.New(contract.Writer)
	})
	checkerMu sync.Mutex //nolint:gochecknoglobals // guards checker
)

// checked checks raw JSON against a contract, or one definition of it.
func checked(name, def string, raw []byte) error {
	c, err := checker()
	if err != nil {
		return err
	}
	checkerMu.Lock()
	defer checkerMu.Unlock()
	return c.CheckBytes(name, def, raw)
}

// shapeFits says whether a value has the shape common.json $defs.settingValue gives its type.
func shapeFits(value contract.SettingValue) bool {
	raw, err := json.Marshal(value)
	return err == nil && checked("common", "settingValue", raw) == nil
}

// frameworkStart is the framework's starting value of a setting for one target, or false when the code must state it.
func frameworkStart(declaration Declaration, target *string) (contract.SettingValue, bool) {
	if len(declaration.FrameworkStart) == 0 {
		return contract.SettingValue{}, false
	}
	return contract.SettingValue{
		Key: contract.SettingKey(declaration.Key), Type: contract.SettingType(declaration.Type),
		Value: declaration.FrameworkStart, Target: target,
	}, true
}

// sameValue says whether two values of one setting are the same: durations by length, roles as a set, text exactly.
func sameValue(declaration Declaration, a, b any) bool {
	switch declaration.Unit {
	case unitChars:
		left, leftOK := a.(string)
		right, rightOK := b.(string)
		return leftOK == rightOK && left == right
	case unitRoles:
		return sameSet(stringsOf(a), stringsOf(b))
	}
	left, leftOK := measureOf(declaration, a)
	right, rightOK := measureOf(declaration, b)
	return leftOK == rightOK && (!leftOK || left == right)
}

// stringsOf is a decoded list of text, leaving out anything that is not text.
func stringsOf(value any) []string {
	list, _ := value.([]any)
	out := make([]string, 0, len(list))
	for _, one := range list {
		if text, ok := one.(string); ok {
			out = append(out, text)
		}
	}
	return out
}

// sameSet says whether two lists hold the same roles.
func sameSet(a, b []string) bool {
	return len(a) == len(b) && containsAll(b, a)
}

// containsAll says whether every role of some is in all.
func containsAll(all, some []string) bool {
	for _, one := range some {
		found := false
		for _, held := range all {
			found = found || held == one
		}
		if !found {
			return false
		}
	}
	return true
}

// idOf is the identity of a value within a version: its key and its target.
func idOf(value contract.SettingValue) string {
	if value.Target == nil {
		return string(value.Key) + "\n"
	}
	return string(value.Key) + "\n" + *value.Target
}
