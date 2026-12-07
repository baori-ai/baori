package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
)

// fitFile is conformance/settings-fit/cases.json, the file the TypeScript test reads too.
type fitFile struct {
	CodeVersion   string `json:"code_version"`
	Agent         string `json:"agent"`
	ConfigVersion string `json:"config_version"`
	Cases         []struct {
		Name     string                  `json:"name"`
		Values   []contract.SettingValue `json:"values"`
		Expected string                  `json:"expected"`
	} `json:"cases"`
}

// refundCode is the code version settings of the refund agent of the release conformance fixture.
func refundCode(t *testing.T, path, agent string) contract.CodeSettings {
	t.Helper()
	payload, err := os.ReadFile(filepath.Join(contractRoot, path)) //nolint:gosec // a fixed path under packages/contract
	if err != nil {
		t.Fatal(err)
	}
	code, refusal := CodeSettingsOf(payload, agent)
	if refusal != nil {
		t.Fatalf("CodeSettingsOf refused: %+v", refusal)
	}
	return code
}

// exampleConfig is the config version example, its values replaced.
func exampleConfig(t *testing.T, path string, values []contract.SettingValue) contract.ConfigVersion {
	t.Helper()
	var version contract.ConfigVersion
	readJSON(t, path, &version)
	version.Values = values
	return version
}

func codesOf(fit Fit) string {
	if fit.OK() {
		return "fits"
	}
	codes := make([]string, 0, len(fit.Refusals))
	for _, refusal := range fit.Refusals {
		codes = append(codes, refusal.Code)
	}
	return strings.Join(codes, ",")
}

// @obligation AC-15
// Every fit conformance pair gets its expected answer from the Go FitOf over the Go CodeSettingsOf.
func TestAC15GoFitAgreesWithEveryConformancePair(t *testing.T) {
	var file fitFile
	readJSON(t, "conformance/settings-fit/cases.json", &file)
	if len(file.Cases) == 0 {
		t.Fatal("no fit pairs were read")
	}
	code := refundCode(t, file.CodeVersion, file.Agent)
	for _, pair := range file.Cases {
		if got := codesOf(FitOf(code, exampleConfig(t, file.ConfigVersion, pair.Values))); got != pair.Expected {
			t.Errorf("%s: got %s, want %s", pair.Name, got, pair.Expected)
		}
	}
}

// @obligation AC-15
// The nine waiting settings are refused by FitOf as not declared yet, even when written well.
func TestAC15FitOfRefusesTheNineWaitingSettings(t *testing.T) {
	var file fitFile
	readJSON(t, "conformance/settings-fit/cases.json", &file)
	code := refundCode(t, file.CodeVersion, file.Agent)
	step := stepRefund
	written := map[string]string{
		"budget.park.most": `{"amount_minor":5,"currency":"EUR"}`, "budget.park.wait": `"2h"`,
		"approval.remind_after": `"1h"`, "approval.escalate_after": `"1d"`, "approval.escalate_to": `["finance-lead"]`,
		"step.model": `"small"`, "schedule.when": `"0 9 * * 1"`, "schedule.label": `"Morning run"`,
		"alert.route": `"channel:slack"`,
	}
	count := 0
	for _, row := range Table() {
		if row.Status != statusWaiting {
			continue
		}
		count++
		var target *string
		if row.Target == targetStep {
			target = &step
		}
		value := typed(t, row.Key, json.RawMessage(written[row.Key]), target)
		if got := codesOf(FitOf(code, exampleConfig(t, file.ConfigVersion, []contract.SettingValue{value}))); got !=
			CodeNotDeclaredYet {
			t.Errorf("%s: got %s, want %s", row.Key, got, CodeNotDeclaredYet)
		}
	}
	if count != 9 {
		t.Fatalf("got %d waiting settings, want 9", count)
	}
}

// @obligation AC-15
// CodeSettingsOf reads hosts, budget, approvals and the framework's starting values from the release fixture, and
// refuses a payload that is no release or an agent the release lacks.
func TestAC15CodeSettingsOfReadsTheReleaseFixture(t *testing.T) {
	code := refundCode(t, "conformance/release/pass/first-release.json", agentRefund)
	keys := make([]string, 0, len(code.Settings))
	for _, one := range code.Settings {
		keys = append(keys, string(one.Key))
	}
	want := "host.on,budget.run.money,approval.count,approval.roles,approval.channel,pause,runs.max_per_day"
	if got := strings.Join(keys, ","); got != want || len(code.Candidates.Hosts) != 1 {
		t.Fatalf("got %s with hosts %v, want %s", got, code.Candidates.Hosts, want)
	}
	if _, refusal := CodeSettingsOf([]byte(`{}`), agentRefund); refusal == nil || refusal.Code != CodeNotARelease {
		t.Fatalf("got %+v, want not-a-release", refusal)
	}
	payload, _ := os.ReadFile(filepath.Join(contractRoot, "conformance/release/pass/first-release.json"))
	if _, refusal := CodeSettingsOf(payload, "billing"); refusal == nil || refusal.Code != CodeAgentNotInRelease {
		t.Fatalf("got %+v, want agent-not-in-release", refusal)
	}
}
