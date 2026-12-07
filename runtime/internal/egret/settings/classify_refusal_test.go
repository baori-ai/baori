package settings

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
)

// raw is a setting value written as given, type and all, so a test can write one that does not fit.
func raw(key, kind, value string, target *string) contract.SettingValue {
	return contract.SettingValue{
		Key: contract.SettingKey(key), Type: contract.SettingType(kind), Value: json.RawMessage(value), Target: target,
	}
}

// declared is the table's row for a key.
func declared(t *testing.T, key string) *Declaration {
	t.Helper()
	row, ok := DeclarationOf(key)
	if !ok {
		t.Fatalf("%s is not declared", key)
	}
	return &row
}

// valueCase is one value, the declaration it is checked against and the refusal it must get.
type valueCase struct {
	name        string
	declaration *Declaration
	value       contract.SettingValue
	want        string
}

// valueCases are the values that do not fit their declaration, one per refusal.
func valueCases(t *testing.T) []valueCase {
	t.Helper()
	host, step, wild := hostShop, stepRefund, "*.Shopify.com"
	wait := keyRemind
	return []valueCase{
		{"an undeclared key", nil, raw("budget.year.money", typeMoney, `1`, nil), CodeUndeclared},
		{"another setting", declared(t, KeyBudgetRun), raw(KeyPause, typeSwitch, `true`, nil), CodeOtherSetting},
		{"a value that does not read", declared(t, KeyPause), raw(KeyPause, typeSwitch, `tru`, nil), CodeWrongType},
		{"money as a number", declared(t, KeyBudgetRun), raw(KeyBudgetRun, typeMoney, `5`, nil), CodeWrongType},
		{"a duration as a number", declared(t, wait), raw(wait, typeDuration, `5`, &step), CodeWrongType},
		{"a duration in words", declared(t, wait), raw(wait, typeDuration, `"2 hours"`, &step), CodeWrongType},
		{
			"too many approvers", declared(t, KeyApprovalCount), raw(KeyApprovalCount, typeInteger, `11`, &step),
			CodeOutOfBounds,
		},
		{
			"money with a field too many", declared(t, KeyBudgetRun),
			raw(KeyBudgetRun, typeMoney, `{"amount_minor":5,"currency":"EUR","note":"x"}`, nil), CodeWrongType,
		},
		{"a host with no target", declared(t, KeyHostOn), raw(KeyHostOn, typeSwitch, `true`, nil), CodeWrongTarget},
		{"a pause for one host", declared(t, KeyPause), raw(KeyPause, typeSwitch, `true`, &host), CodeWrongTarget},
		{
			"a host that is not exact", declared(t, KeyHostOn), raw(KeyHostOn, typeSwitch, `true`, &wild),
			CodeHostNotExact,
		},
	}
}

// @obligation AC-15
// TestAC15AValueThatDoesNotFitItsDeclarationIsRefusedAndNeverClassed proves each refusal of one value: a key the table
// does not declare, a value of another setting, a value that does not read, money that is not money, a duration that
// is not one, a number past the bounds, money in a shape the schema refuses, and a target the setting does not take.
func TestAC15AValueThatDoesNotFitItsDeclarationIsRefusedAndNeverClassed(t *testing.T) {
	for _, c := range valueCases(t) {
		for _, got := range []Classed{
			ClassifyChange(c.declaration, nil, &c.value), ClassifyChange(c.declaration, &c.value, nil),
		} {
			if got.Refusal == nil || got.Refusal.Code != c.want || got.Class != "" {
				t.Errorf("%s: got %+v, want %s and no class", c.name, got, c.want)
			}
		}
	}
	if got := ClassifyChange(nil, nil, nil); got.Refusal == nil || got.Refusal.Code != CodeUndeclared {
		t.Fatalf("got %+v, want an undeclared refusal with no value at all", got)
	}
}

// @obligation AC-15
// TestAC15TwoTargetsOrTwoCurrenciesAreNeverComparedAndAMissingValueWithNoStartIsUnknown proves a pair of two targets
// or of two currencies is refused, a missing value with no framework start is unknown, and two missing values of a
// setting with a framework start are the start against itself.
func TestAC15TwoTargetsOrTwoCurrenciesAreNeverComparedAndAMissingValueWithNoStartIsUnknown(t *testing.T) {
	one, other := stepRefund, "send_mail"
	count := declared(t, KeyApprovalCount)
	a, b := raw(KeyApprovalCount, typeInteger, `1`, &one), raw(KeyApprovalCount, typeInteger, `2`, &other)
	if got := ClassifyChange(count, &a, &b); got.Refusal == nil || got.Refusal.Code != CodeWrongTarget ||
		!strings.Contains(got.Refusal.Sentence, one+" and "+other) {
		t.Fatalf("got %+v, want two targets refused", got)
	}
	run := declared(t, KeyBudgetRun)
	euros := raw(KeyBudgetRun, typeMoney, `{"amount_minor":5,"currency":"EUR"}`, nil)
	dollars := raw(KeyBudgetRun, typeMoney, `{"amount_minor":5,"currency":"USD"}`, nil)
	if got := ClassifyChange(run, &euros, &dollars); got.Refusal == nil || got.Refusal.Code != CodeCurrencyDiffers {
		t.Fatalf("got %+v, want two currencies refused", got)
	}
	if got := ClassifyChange(run, nil, &euros); got.Refusal != nil || got.Class != ClassUnknown {
		t.Fatalf("got %+v, want unknown with no starting value", got)
	}
	if got := ClassifyChange(declared(t, KeyPause), nil, nil); got.Refusal != nil || got.Class != ClassEquivalent {
		t.Fatalf("got %+v, want the framework start equal to itself", got)
	}
}

// @obligation AC-15
// TestAC15AConfigChangeIsRefusedOnAKeySetTwiceAnUndeclaredKeyOrAValueThatDoesNotFit proves ClassifyConfigChange
// refuses a key set twice in the old, the new or the starting values, an undeclared key and a value out of bounds,
// leaves an unchanged setting out of the rows, and shows a new setting with no start as unknown with no old value.
func TestAC15AConfigChangeIsRefusedOnAKeySetTwiceAnUndeclaredKeyOrAValueThatDoesNotFit(t *testing.T) {
	paused := raw(KeyPause, typeSwitch, `true`, nil)
	twice := []contract.SettingValue{paused, paused}
	step := stepRefund
	for name, change := range map[string]ConfigChange{
		CodeDuplicate + " old":   ClassifyConfigChange(twice, nil, nil),
		CodeDuplicate + " new":   ClassifyConfigChange(nil, twice, nil),
		CodeDuplicate + " start": ClassifyConfigChange(nil, nil, twice),
		CodeUndeclared: ClassifyConfigChange(nil, []contract.SettingValue{
			raw("budget.year.money", typeMoney, `1`, nil),
		}, nil),
		CodeOutOfBounds: ClassifyConfigChange(nil, []contract.SettingValue{
			raw(KeyApprovalCount, typeInteger, `11`, &step),
		}, nil),
	} {
		failIf(t, change.Refusal == nil || !strings.HasPrefix(name, change.Refusal.Code) || len(change.Rows) != 0,
			"%s: got %+v, want that refusal and no rows", name, change)
	}
	euros := raw(KeyBudgetRun, typeMoney, `{"amount_minor":5,"currency":"EUR"}`, nil)
	change := ClassifyConfigChange([]contract.SettingValue{paused}, []contract.SettingValue{paused, euros}, nil)
	failIf(t, change.Refusal != nil || len(change.Rows) != 1 || change.Rows[0].Key != KeyBudgetRun ||
		change.Rows[0].Old != nil || change.Rows[0].Class != ClassUnknown || !change.NeedsOwner,
		"got %+v, want one unknown row for the new budget and none for the same pause", change)
}
