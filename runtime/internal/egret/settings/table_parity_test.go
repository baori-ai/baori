package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// contractRoot is packages/contract, where the settings table, the conformance pairs and the examples live.
const contractRoot = "../../../../packages/contract"

// The names the settings tests write more than once.
const (
	agentRefund = "refund"
	stepRefund  = "issue_refund"
	euro        = "EUR"
	fieldKey    = "key"
	fieldTarget = "target"
	fieldType   = "type"
	fieldValue  = "value"
	envProd     = "production"
	agentOther  = "billing"
	viaEmail    = "email"
	roleFinance = "finance-lead"
	hostShop    = "api.shopify.com"
	fieldMinor  = "amount_minor"
	keyRemind   = "approval.remind_after"
)

// readJSON reads a file of packages/contract as plain JSON.
func readJSON(t *testing.T, path string, into any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(contractRoot, path)) //nolint:gosec // a fixed path under packages/contract
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

// must fails the test on an error.
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// failIf fails the test with the message when bad is true.
func failIf(t *testing.T, bad bool, format string, args ...any) {
	t.Helper()
	if bad {
		t.Fatalf(format, args...)
	}
}

// plain is a value as plain JSON reads it, so two values compare by content and not by Go field order.
func plain(t *testing.T, value any) any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// @obligation AC-15
// The Go settings table equals the settingTable const of code-settings.json, row for row and field for field.
func TestAC15GoSettingsTableEqualsCodeSettingsJSON(t *testing.T) {
	var schema struct {
		Defs struct {
			SettingTable struct {
				Const []any `json:"const"`
			} `json:"settingTable"`
		} `json:"$defs"`
	}
	readJSON(t, "schema/code-settings.json", &schema)
	want := plain(t, schema.Defs.SettingTable.Const)
	if got := plain(t, Table()); !reflect.DeepEqual(got, want) {
		t.Fatalf("the Go table differs from code-settings.json:\n got %v\nwant %v", got, want)
	}
	for _, row := range Table() {
		if found, ok := DeclarationOf(row.Key); !ok || found.Name != row.Name {
			t.Fatalf("DeclarationOf(%s) does not find its row", row.Key)
		}
	}
	if _, ok := DeclarationOf("budget.year.money"); ok {
		t.Fatal("an undeclared key was found")
	}
}

// @obligation AC-15
// Nine settings wait for the release-carried settings follow-up, as the 2026-12-03 rulings mark them.
func TestAC15NineSettingsAreWaiting(t *testing.T) {
	var waiting []string
	for _, row := range Table() {
		if row.Status == statusWaiting {
			waiting = append(waiting, row.Key)
		}
	}
	want := []string{
		"budget.park.most", "budget.park.wait", keyRemind, "approval.escalate_after",
		"approval.escalate_to", "step.model", "schedule.when", "schedule.label", "alert.route",
	}
	if !reflect.DeepEqual(waiting, want) {
		t.Fatalf("got waiting %v, want %v", waiting, want)
	}
}
