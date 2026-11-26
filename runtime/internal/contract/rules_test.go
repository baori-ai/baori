package contract

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// stagingName is the environment the call tests name.
const stagingName = "staging"

func examplePolicy(t *testing.T) TrustPolicy {
	t.Helper()
	var policy TrustPolicy
	raw := readFile(t, filepath.Join(conformanceDir, "trust-policy", "pass", "example.json"))
	if err := json.Unmarshal(raw, &policy); err != nil {
		t.Fatal(err)
	}
	return policy
}

func codesOf(problems []RuleProblem) []string {
	codes := make([]string, 0, len(problems))
	for _, one := range problems {
		codes = append(codes, one.Code)
	}
	return codes
}

// TestCallsMustNameEnvironmentsOfThePolicyOnce proves the calls rules: a pair appears once and both of its
// environments are production or an environment of the policy.
//
// @obligation UE-03
// @obligation AC-59
func TestCallsMustNameEnvironmentsOfThePolicyOnce(t *testing.T) {
	policy := examplePolicy(t)
	if got := PolicyRuleProblems(policy); len(got) != 0 {
		t.Fatalf("the example breaks no rule, got %v", got)
	}
	pair := TrustPolicyCallsItem{CallerEnvironment: stagingName, CalleeEnvironment: "bank-sandbox", Entries: []string{"x"}}
	policy.Calls = []TrustPolicyCallsItem{pair, {CallerEnvironment: "production", CalleeEnvironment: stagingName}}
	if got := PolicyRuleProblems(policy); len(got) != 0 {
		t.Fatalf("production and listed environments are known, got %v", got)
	}
	policy.Calls = []TrustPolicyCallsItem{pair, pair}
	if got := codesOf(PolicyRuleProblems(policy)); !slices.Equal(got, []string{CodePolicyCallsDuplicate}) {
		t.Fatalf("a duplicate pair, got %v", got)
	}
	policy.Calls = []TrustPolicyCallsItem{{CallerEnvironment: "qa", CalleeEnvironment: stagingName}}
	got := PolicyRuleProblems(policy)
	if len(got) != 1 || got[0].Code != CodePolicyCallsUnknownEnvironment ||
		got[0].Path != "/calls/0/caller_environment" || !strings.Contains(got[0].Message, "qa") {
		t.Fatalf("an unknown environment, got %v", got)
	}
}

// TestNoEnvironmentRunsAboveThePlan proves limits.max_runs_per_day caps every environment, and no limits is unlimited.
//
// @obligation UE-03
// @obligation AC-3
func TestNoEnvironmentRunsAboveThePlan(t *testing.T) {
	policy := examplePolicy(t)
	policy.Limits = &TrustPolicyLimits{MaxEnvironments: 3}
	if got := PolicyRuleProblems(policy); len(got) != 0 {
		t.Fatalf("no runs limit is unlimited, got %v", got)
	}
	ceiling := int64(500)
	policy.Limits.MaxRunsPerDay = &ceiling
	got := PolicyRuleProblems(policy)
	if len(got) != 1 || got[0].Code != CodePolicyRunsOverLimit ||
		got[0].Path != "/environments/staging/max_runs_per_day" {
		t.Fatalf("staging runs 1000 over a plan of 500, got %v", got)
	}
	if !slices.Equal(PolicyRuleCodes(), []string{
		CodePolicyCallsDuplicate, CodePolicyCallsUnknownEnvironment, CodePolicyRunsOverLimit,
	}) {
		t.Fatal("the rule codes are the three of policy-rules.ts")
	}
}

// TestTheRoadSchemasCheckInGo proves the desired upload body and the people document are checked in Go.
//
// @obligation UE-06
// @obligation AC-8
func TestTheRoadSchemasCheckInGo(t *testing.T) {
	c, err := New(Writer)
	if err != nil {
		t.Fatal(err)
	}
	body := `{"desired":{"payloadType":"application/vnd.baori.c9.desired-state.v1+json","payload":"eyJ4IjoxfQ==",` +
		`"signatures":[{"keyid":"k","sig":"MEUCIQ=="}]},"release_bundle":"AAAA"}`
	if err := c.CheckBytes(desiredUpload, "DesiredUpload", []byte(body)); err != nil {
		t.Errorf("a desired upload body must pass: %v", err)
	}
	withState := strings.Replace(body, `"release_bundle"`, `"company_state":"active","release_bundle"`, 1)
	if c.CheckBytes(desiredUpload, "DesiredUpload", []byte(withState)) == nil {
		t.Error("a desired upload carrying company_state must fail")
	}
	request := `{"environment":"staging","content_type":"application/vnd.baori.desired-upload.v1+json",` +
		`"content_length":1048577}`
	if c.CheckBytes(desiredUpload, "", []byte(request)) == nil {
		t.Error("a desired upload over 1 MiB must fail")
	}
	people := `{"project":"P-01M8A2B3C4D5E6F7G8H9J0K1M2","environment":"staging","people":["a@b.example"],` +
		`"issued_at":"2026-11-26T09:00:00Z","contract_version":"1"}`
	if err := c.CheckBytes("people-document", "", []byte(people)); err != nil {
		t.Errorf("a people document must pass: %v", err)
	}
}
