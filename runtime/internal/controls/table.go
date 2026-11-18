// Package controls is Pause, Stop and Emergency stop on one guard store: the B7 table read from the contract, the
// moves between controls, the record of every control and refused attempt, and the verdict each choke point asks for
// its column. It reads the run database every time, so every guard process on one store obeys one state.
package controls

import (
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// A byte copy of packages/contract/schema/controls.json, because go:embed cannot reach outside this module. A test
// holds the two equal, and this line refreshes the copy.
//
//go:generate cp ../../../packages/contract/schema/controls.json controls.schema.json
//go:embed controls.schema.json
var contractSchema []byte

// Column is one column of the B7 table.
type Column struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Row is one control of the B7 table: its name, its undo, and its words for each column.
type Row struct {
	Action   string            `json:"action"`
	Name     string            `json:"name"`
	Undo     string            `json:"undo"`
	UndoName string            `json:"undoName"`
	Cells    map[string]string `json:"cells"`
}

// Table is the B7 table, word for word, as the contract defines it.
type Table struct {
	Columns []Column `json:"columns"`
	Rows    []Row    `json:"rows"`
}

// Load reads the B7 table from the contract's controls.json.
func Load() (Table, error) {
	var doc struct {
		Defs struct {
			Table struct {
				Const Table `json:"const"`
			} `json:"controlTable"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(contractSchema, &doc); err != nil {
		return Table{}, fmt.Errorf("reading the B7 table of the contract: %w", err)
	}
	return doc.Defs.Table.Const, nil
}

// Row gives the row of a control.
func (t Table) Row(action string) (Row, bool) {
	for _, row := range t.Rows {
		if row.Action == action {
			return row, true
		}
	}
	return Row{}, false
}

// Name gives the section 3 word of a control or an undo, and none for no control.
func (t Table) Name(action string) string {
	for _, row := range t.Rows {
		if row.Action == action {
			return row.Name
		}
		if row.Undo == action {
			return row.UndoName
		}
	}
	return names()[action]
}

func names() map[string]string {
	return map[string]string{
		store.ControlNone: "no control", store.ControlRelease: "Release", store.ControlCancel: "Cancel",
	}
}

// outcomes gives the outcome each cell of the table means, by its words.
func outcomes() map[string]string {
	return map[string]string{
		"Queued for later":                seams.OutcomeQueue,
		"Finishes":                        seams.OutcomeFinish,
		"Keep waiting":                    seams.OutcomeWait,
		"Skipped, shown as skipped":       seams.OutcomeSkip,
		"Accepted; resumes after unpause": seams.OutcomeKeep,
		"Refused":                         seams.OutcomeRefuse,
		"Stops at the next checkpoint":    seams.OutcomeStop,
		"Cancelled, with a reason":        seams.OutcomeCancel,
		"Off":                             seams.OutcomeOff,
		"Refused at once":                 seams.OutcomeRefuseAtOnce,
		"Held, not cancelled":             seams.OutcomeHold,
		"Held":                            seams.OutcomeHold,
	}
}

// Outcome gives what a control does to one column, read from the table's words. Running work that stops at the next
// checkpoint then follows the parked runs column, so Stop ends it and Emergency stop holds it.
func (t Table) Outcome(action, column string) (string, error) {
	row, found := t.Row(action)
	if !found {
		return seams.OutcomeAsToday, nil
	}
	outcome, known := outcomes()[row.Cells[column]]
	if !known {
		return "", fmt.Errorf("the B7 table has no outcome for %s under %s", column, row.Name)
	}
	if column == seams.ColumnRunningWork && outcome == seams.OutcomeStop {
		if parked, _ := t.Outcome(action, seams.ColumnParkedRuns); parked == seams.OutcomeHold {
			return seams.OutcomeHold, nil
		}
	}
	return outcome, nil
}
