package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/contract"
)

// approversFile writes an approvers.json naming olivia as the owner and sam as a plain person, by trust-policy ids.
func approversFile(t *testing.T) approvers.File {
	t.Helper()
	person := func(id string, operator bool) map[string]any {
		return map[string]any{
			"roles": []string{}, "channels": map[string]string{}, "operator": operator,
			"users": map[string]string{OwnerIssuer: id},
		}
	}
	raw, err := json.Marshal(map[string]any{"format": 1, "people": map[string]any{
		"olivia": person("person-olivia", true), "sam": person("person-sam", false),
	}})
	must(t, err)
	path := filepath.Join(t.TempDir(), "approvers.json")
	must(t, os.WriteFile(path, raw, 0o600))
	return approvers.File{Path: path}
}

// @obligation AC-12
// TestAC12OnlyAPresenceStrictKeyOfThePersonMarkedOwnerSignsAsTheOwner proves the owner is read from approvers.json
// alone: olivia's strict presence key signs as the owner; sam's key, a key with no presence, a key outside the strict
// scope, a key that did not sign, an empty person and no owner reader never do; a file that does not read is an error.
func TestAC12OnlyAPresenceStrictKeyOfThePersonMarkedOwnerSignsAsTheOwner(t *testing.T) {
	owners, ownerKey := ApproversOwners(approversFile(t)), "k-olivia"
	key := func(id, person string, presence bool, scope ...string) contract.TrustPolicyKeysItem {
		return contract.TrustPolicyKeysItem{KeyID: contract.Digest(id), Person: person, Presence: presence, Scope: scope}
	}
	policy := contract.TrustPolicy{Keys: []contract.TrustPolicyKeysItem{
		key("k-silent", "person-olivia", false, scopeStrict), key("k-loose", "person-olivia", true, "loose"),
		key("k-sam", "person-sam", true, scopeStrict), key("k-empty", "", true, scopeStrict),
		key(ownerKey, "person-olivia", true, scopeStrict),
	}}
	for signed, want := range map[string]bool{
		ownerKey: true, "k-sam": false, "k-silent": false, "k-loose": false, "k-empty": false, "k-none": false,
	} {
		got, err := SignedByOwner(policy, []string{signed}, owners)
		failIf(t, err != nil || got != want, "%s: got %v %v, want %v", signed, got, err, want)
	}
	got, err := SignedByOwner(policy, []string{ownerKey}, nil)
	failIf(t, err != nil || got, "got %v %v, want no owner without a reader", got, err)
	broken := filepath.Join(t.TempDir(), "approvers.json")
	must(t, os.WriteFile(broken, []byte("not json"), 0o600))
	got, err = SignedByOwner(policy, []string{ownerKey}, ApproversOwners(approvers.File{Path: broken}))
	failIf(t, err == nil || got, "got %v %v, want an unreadable file to mark nobody and say why", got, err)
}

// @obligation AC-15
// TestAC15FitRefusesAnotherAgentAStepTheCodeLacksAndAKeySetTwiceAndStartsAFrameworkSettingFromTheFramework proves
// FitOf refuses a version for another agent, an undeclared key, a step the code does not have and a key set twice,
// and fits a framework setting the code leaves out against the framework's start, adding it to the values.
func TestAC15FitRefusesAnotherAgentAStepTheCodeLacksAndAKeySetTwiceAndStartsAFrameworkSettingFromTheFramework(
	t *testing.T,
) {
	step, other := stepRefund, "send_mail"
	code := contract.CodeSettings{
		Agent: agentRefund, Candidates: contract.CodeSettingsCandidates{Hosts: []contract.Host{hostShop}},
		Settings: []contract.SettingValue{raw(KeyApprovalCount, typeInteger, `1`, &step)},
	}
	paused := raw(KeyPause, typeSwitch, `true`, nil)
	config := contract.ConfigVersion{Agent: agentOther, Values: []contract.SettingValue{
		raw("budget.year.money", typeMoney, `1`, nil), raw(KeyApprovalCount, typeInteger, `2`, &other), paused, paused,
	}}
	want := strings.Join([]string{CodeOtherAgent, CodeUndeclared, CodeUnknownStep, CodeDuplicate}, ",")
	if got := codesOf(FitOf(code, config)); got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
	fit := FitOf(code, contract.ConfigVersion{Agent: agentRefund, Values: []contract.SettingValue{paused}})
	if !fit.OK() || len(fit.Values) != 2 || fit.Values[1].Key != KeyPause || string(fit.Values[1].Value) != "true" {
		t.Fatalf("got %+v, want the count kept and pause added", fit)
	}
}

// @obligation AC-15
// TestAC15CodeSettingsOfReadsAMonthBudgetAndTheMostApproversOfAStep proves a month budget is read, and a step two
// approvals name takes both roles and the higher required count.
func TestAC15CodeSettingsOfReadsAMonthBudgetAndTheMostApproversOfAStep(t *testing.T) {
	two := int64(2)
	month := contract.Money{AmountMinor: 9000, Currency: euro}
	payload, err := json.Marshal(contract.Release{DocType: "release", Projection: contract.ReleaseProjection{
		Agents: []contract.ReleaseAgentDef{{
			Name: agentRefund, Budget: contract.ReleaseAgentDefBudget{PerMonth: &month},
			Approvals: []contract.ReleaseAgentDefApprovalsItem{
				{Step: stepRefund, Who: "approver", Channel: viaEmail},
				{Step: stepRefund, Who: roleFinance, Channel: viaEmail, RequiredCount: &two},
			},
		}},
	}})
	must(t, err)
	code, refusal := CodeSettingsOf(payload, agentRefund)
	failIf(t, refusal != nil, "got %+v, want the release read", refusal)
	by := map[string]string{}
	for _, value := range code.Settings {
		by[string(value.Key)] = string(value.Value)
	}
	failIf(t, by[KeyBudgetMonth] != `{"amount_minor":9000,"currency":"EUR"}` || by[KeyApprovalCount] != "2" ||
		by[KeyApprovalRoles] != `["approver","finance-lead"]`, "got %v, want the month budget, 2 and both roles", by)
}

// @obligation AC-19
// TestAC19AnAppliedStoreThatCannotBeReadOrWrittenKeepsWhatItHeld proves a store whose file does not read fails a get,
// and a store whose folder cannot be written fails a put and a remove and keeps nothing new.
func TestAC19AnAppliedStoreThatCannotBeReadOrWrittenKeepsWhatItHeld(t *testing.T) {
	broken := t.TempDir()
	must(t, os.WriteFile(filepath.Join(broken, AppliedFile), []byte("not json"), 0o600))
	_, _, err := (&Store{Dir: broken}).Get(agentRefund, envProd)
	failIf(t, err == nil, "got no error, want a file that does not read to fail")
	locked := t.TempDir()
	must(t, os.Chmod(locked, 0o500))                  //nolint:gosec // a read-only test folder
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) }) //nolint:gosec // give the folder back for cleanup
	store := &Store{Dir: locked}
	failIf(t, store.Put(version(t, 1)) == nil || store.Remove(agentRefund, envProd) == nil,
		"got no error, want a folder that cannot be written to fail")
	_, found, err := store.Get(agentRefund, envProd)
	failIf(t, err != nil || found, "got %v %v, want nothing kept", found, err)
	failIf(t, !errors.Is(WriteAtomic(filepath.Join(locked, "x"), ".x-*", nil), os.ErrPermission),
		"want the write refused for permission")
}
