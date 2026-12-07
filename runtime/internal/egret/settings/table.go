// Package settings is the Go side of the config version road: the settings table, the classifier and the fit
// check, ported from packages/contract/src/settings and proven on the same conformance pair files; the writer checks
// of a config version; the chain of applied versions per agent and environment; the owner rule; and the overlay that
// lays an applied version over the plan of each new run.
package settings

import (
	"encoding/json"
	"sync"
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
