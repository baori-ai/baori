// Package settings is the Go side of the config version road (#120): the settings table, the classifier and the fit
// check, ported from packages/contract/src/settings and proven on the same conformance pair files; the writer checks
// of a config version; the chain of applied versions per agent and environment; the owner rule; and the overlay that
// lays an applied version over the plan of each new run.
package settings

import (
	"encoding/json"
	"regexp"
	"strconv"
	"sync"
	"unicode/utf16"

	"github.com/baori-ai/baori/runtime/internal/contract"
)

// Bounds are the inclusive bounds a value's measure stays within, in the declaration's unit.
type Bounds struct {
	Min int64 `json:"min"`
	Max int64 `json:"max"`
}

// Declaration is one row of the settings table, field for field as code-settings.json $defs.declaration writes it.
type Declaration struct {
	Key            string          `json:"key"`
	Name           string          `json:"name"`
	Type           string          `json:"type"`
	Unit           string          `json:"unit"`
	Bounds         Bounds          `json:"bounds"`
	Layer          string          `json:"layer"`
	Target         string          `json:"target"`
	Change         string          `json:"change"`
	StartsFrom     string          `json:"starts_from"`
	FrameworkStart json.RawMessage `json:"framework_start,omitempty"`
	Status         string          `json:"status"`
}

// The words of the table the Go code reads by name.
const (
	statusReady   = "ready"
	statusWaiting = "waiting"
	targetAgent   = "agent"
	targetStep    = "step"
	targetHost    = "host"
	unitOnOff     = "on-off"
	unitMinor     = "minor-units"
	unitSeconds   = "seconds"
	unitRoles     = "roles"
	unitChars     = "characters"
	layerEnv      = "environment"
	fromCode      = "code"
	fromFramework = "framework"
	changeUnknown = "unknown"
	changeWider   = "higher-is-wider"
	changeMore    = "more-is-wider"
	typeMoney     = "money"
	typeRoles     = "roles"
	typeDuration  = "duration"
	typeSwitch    = "switch"
	typeInteger   = "integer"
	wordLabel     = "label"
)

// The setting keys the Go code reads by name.
const (
	KeyHostOn        = "host.on"
	KeyBudgetRun     = "budget.run.money"
	KeyBudgetMonth   = "budget.month.money"
	KeyApprovalCount = "approval.count"
	KeyApprovalRoles = "approval.roles"
	KeyApprovalChan  = "approval.channel"
	KeyPause         = "pause"
	KeyRunsPerDay    = "runs.max_per_day"
)

// maxMoney is the largest money amount of the table, in minor units, and maxDuration its longest duration, 30 days.
const (
	maxMoney    = 100000000000
	maxDuration = 2592000
	minDuration = 60
)

// Table is the Go copy of the settingTable const of packages/contract/schema/code-settings.json, row for row; the
// parity test proves the two equal.
func Table() []Declaration { //nolint:funlen // one row per setting, as the JSON table lists them
	return []Declaration{
		{
			Key: KeyHostOn, Name: "Host", Type: typeSwitch, Unit: unitOnOff, Bounds: Bounds{0, 1}, Layer: layerEnv,
			Target: targetHost, Change: "on-is-wider", StartsFrom: fromCode, Status: statusReady,
		},
		{
			Key: KeyBudgetRun, Name: "Budget per run", Type: typeMoney, Unit: unitMinor, Bounds: Bounds{0, maxMoney},
			Layer: layerEnv, Target: targetAgent, Change: changeWider, StartsFrom: fromCode, Status: statusReady,
		},
		{
			Key: KeyBudgetMonth, Name: "Budget per month", Type: typeMoney, Unit: unitMinor,
			Bounds: Bounds{0, maxMoney}, Layer: layerEnv, Target: targetAgent, Change: changeWider,
			StartsFrom: fromCode, Status: statusReady,
		},
		{
			Key: "budget.park.most", Name: "Highest raise while parked", Type: typeMoney, Unit: unitMinor,
			Bounds: Bounds{0, maxMoney}, Layer: layerEnv, Target: targetAgent, Change: changeWider,
			StartsFrom: fromCode, Status: statusWaiting,
		},
		{
			Key: "budget.park.wait", Name: "Parked run waits", Type: typeDuration, Unit: unitSeconds,
			Bounds: Bounds{minDuration, maxDuration}, Layer: layerEnv, Target: targetAgent, Change: changeUnknown,
			StartsFrom: fromCode, Status: statusWaiting,
		},
		{
			Key: KeyApprovalCount, Name: "Approvers needed", Type: typeInteger, Unit: "approvers",
			Bounds: Bounds{0, 10}, Layer: layerEnv, Target: targetStep, Change: "higher-is-narrower",
			StartsFrom: fromCode, Status: statusReady,
		},
		{
			Key: KeyApprovalRoles, Name: "Approver roles", Type: typeRoles, Unit: unitRoles, Bounds: Bounds{1, 10},
			Layer: layerEnv, Target: targetStep, Change: changeMore, StartsFrom: fromCode, Status: statusReady,
		},
		{
			Key: "approval.remind_after", Name: "First reminder after", Type: typeDuration, Unit: unitSeconds,
			Bounds: Bounds{minDuration, maxDuration}, Layer: layerEnv, Target: targetStep, Change: changeWider,
			StartsFrom: fromCode, Status: statusWaiting,
		},
		{
			Key: "approval.escalate_after", Name: "Escalate after", Type: typeDuration, Unit: unitSeconds,
			Bounds: Bounds{minDuration, maxDuration}, Layer: layerEnv, Target: targetStep, Change: changeWider,
			StartsFrom: fromCode, Status: statusWaiting,
		},
		{
			Key: "approval.escalate_to", Name: "Escalate to", Type: typeRoles, Unit: unitRoles, Bounds: Bounds{0, 10},
			Layer: layerEnv, Target: targetStep, Change: changeMore, StartsFrom: fromCode, Status: statusWaiting,
		},
		{
			Key: KeyApprovalChan, Name: "Approval channel", Type: "channel", Unit: unitChars, Bounds: Bounds{1, 32},
			Layer: layerEnv, Target: targetStep, Change: changeUnknown, StartsFrom: fromCode, Status: statusReady,
		},
		{
			Key: KeyPause, Name: "Pause", Type: typeSwitch, Unit: unitOnOff, Bounds: Bounds{0, 1}, Layer: layerEnv,
			Target: targetAgent, Change: "on-is-narrower", StartsFrom: fromFramework,
			FrameworkStart: json.RawMessage("false"), Status: statusReady,
		},
		{
			Key: KeyRunsPerDay, Name: "Most runs per day", Type: typeInteger, Unit: "runs-per-day",
			Bounds: Bounds{1, 10000000}, Layer: layerEnv, Target: targetAgent, Change: changeWider,
			StartsFrom: fromFramework, FrameworkStart: json.RawMessage("10000000"), Status: statusReady,
		},
		{
			Key: "step.model", Name: "Model", Type: "model", Unit: unitChars, Bounds: Bounds{1, 128},
			Layer: layerEnv, Target: targetStep, Change: changeUnknown, StartsFrom: fromCode, Status: statusWaiting,
		},
		{
			Key: "schedule.when", Name: "Schedule", Type: "schedule", Unit: unitChars, Bounds: Bounds{9, 100},
			Layer: layerEnv, Target: targetAgent, Change: changeUnknown, StartsFrom: fromCode, Status: statusWaiting,
		},
		{
			Key: "schedule.label", Name: "Schedule label", Type: wordLabel, Unit: unitChars, Bounds: Bounds{1, 80},
			Layer: layerEnv, Target: targetAgent, Change: wordLabel, StartsFrom: fromCode, Status: statusWaiting,
		},
		{
			Key: "alert.route", Name: "Alert route", Type: "route", Unit: unitChars, Bounds: Bounds{6, 70},
			Layer: layerEnv, Target: targetAgent, Change: changeUnknown, StartsFrom: fromCode, Status: statusWaiting,
		},
	}
}

// byKey is the table by key, built once.
var byKey = sync.OnceValue(func() map[string]Declaration { //nolint:gochecknoglobals // built once from Table
	rows := map[string]Declaration{}
	for _, row := range Table() {
		rows[row.Key] = row
	}
	return rows
})

// DeclarationOf is the declaration of one setting by its key, or false when the table does not declare it.
func DeclarationOf(key string) (Declaration, bool) {
	row, ok := byKey()[key]
	return row, ok
}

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
