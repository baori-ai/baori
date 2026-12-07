package settings

import (
	"encoding/json"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
)

// classifyPair is one pair of conformance/settings-classify/cases.json, the file the TypeScript test reads too.
type classifyPair struct {
	Key    string          `json:"key"`
	Target *string         `json:"target"`
	Old    json.RawMessage `json:"old"`
	New    json.RawMessage `json:"new"`
	Class  string          `json:"class"`
}

// typed is a value written with the type its declaration names.
func typed(t *testing.T, key string, raw json.RawMessage, target *string) contract.SettingValue {
	t.Helper()
	declaration, ok := DeclarationOf(key)
	if !ok {
		t.Fatalf("%s is not declared", key)
	}
	return contract.SettingValue{
		Key: contract.SettingKey(key), Type: contract.SettingType(declaration.Type), Value: raw, Target: target,
	}
}

// @obligation AC-15
// Every classify conformance pair gets its expected class from the Go ClassifyChange, and every row has a pair.
func TestAC15GoClassifyAgreesWithEveryConformancePair(t *testing.T) {
	var file struct {
		Cases []classifyPair `json:"cases"`
	}
	readJSON(t, "conformance/settings-classify/cases.json", &file)
	if len(file.Cases) == 0 {
		t.Fatal("no classify pairs were read")
	}
	covered := map[string]bool{}
	for _, pair := range file.Cases {
		declaration, _ := DeclarationOf(pair.Key)
		old, next := typed(t, pair.Key, pair.Old, pair.Target), typed(t, pair.Key, pair.New, pair.Target)
		got := ClassifyChange(&declaration, &old, &next)
		if got.Refusal != nil || got.Class != pair.Class {
			t.Errorf("%s %s -> %s: got %+v, want %s", pair.Key, pair.Old, pair.New, got, pair.Class)
		}
		covered[pair.Key] = true
	}
	for _, row := range Table() {
		if !covered[row.Key] {
			t.Errorf("%s has no classify pair", row.Key)
		}
	}
}

// @obligation AC-18
// Swapping one approver role for another, neither wider nor narrower, is class unknown and needs the owner, for one
// setting and for a whole config change.
func TestAC18AnApproverRoleSwapIsUnknownAndNeedsTheOwner(t *testing.T) {
	step := stepRefund
	declaration, _ := DeclarationOf(KeyApprovalRoles)
	old := typed(t, KeyApprovalRoles, json.RawMessage(`["approver","finance-lead"]`), &step)
	swapped := typed(t, KeyApprovalRoles, json.RawMessage(`["approver","support-lead"]`), &step)
	got := ClassifyChange(&declaration, &old, &swapped)
	if got.Class != ClassUnknown || !NeedsOwner(got.Class) {
		t.Fatalf("got %+v, want unknown and needing the owner", got)
	}
	change := ClassifyConfigChange([]contract.SettingValue{old}, []contract.SettingValue{swapped}, nil)
	if change.Refusal != nil || change.Class != ClassUnknown || !change.NeedsOwner || len(change.Rows) != 1 {
		t.Fatalf("got %+v, want one unknown row needing the owner", change)
	}
	fewer := typed(t, KeyApprovalRoles, json.RawMessage(`["approver"]`), &step)
	if narrowed := ClassifyConfigChange([]contract.SettingValue{old}, []contract.SettingValue{fewer}, nil); narrowed.
		Class != ClassNarrowing || narrowed.NeedsOwner {
		t.Fatalf("got %+v, want a narrowing that needs no owner", narrowed)
	}
}

// @obligation AC-17
// A setting left out of the newer version is classed against the code's starting value, and a framework setting
// left out against the framework's starting value.
func TestAC17ALeftOutSettingIsClassedAgainstItsStartingValue(t *testing.T) {
	start := typed(t, KeyBudgetRun, json.RawMessage(`{"amount_minor":500,"currency":"EUR"}`), nil)
	raised := typed(t, KeyBudgetRun, json.RawMessage(`{"amount_minor":900,"currency":"EUR"}`), nil)
	paused := typed(t, KeyPause, json.RawMessage(`true`), nil)
	starting := []contract.SettingValue{start}
	change := ClassifyConfigChange([]contract.SettingValue{raised, paused}, nil, starting)
	if change.Refusal != nil || len(change.Rows) != 2 {
		t.Fatalf("got %+v, want two rows back to the starting values", change)
	}
	if change.Rows[0].Class != ClassNarrowing || string(change.Rows[0].New) != string(start.Value) {
		t.Fatalf("got %+v, want the budget back at 500, narrowing", change.Rows[0])
	}
	if change.Rows[1].Class != ClassWidening || string(change.Rows[1].New) != "false" {
		t.Fatalf("got %+v, want pause back off, widening", change.Rows[1])
	}
	if change.Class != ClassWidening || !change.NeedsOwner {
		t.Fatalf("got %s, want the widest class widening", change.Class)
	}
}
