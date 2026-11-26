package egret

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/schema"
)

// contractRoot is packages/contract, where the protocol schemas and their samples live.
const contractRoot = "../../../packages/contract"

// The values the observed-state tests repeat.
const (
	envStaging  = "staging"
	releaseR1   = "r-1"
	digestUpper = "sha256:AB"
)

// @obligation AC-6
// AC-6: a report with an extra field is refused, a failure is a code rather than text, every state-changing call
// carries an idempotency key and the contract version, and a body over the size limit is refused (INV-5).
func TestAc6RefusesAnExtraField(t *testing.T) {
	good := `{"environment":"production","release":"r1","health":"ok","at":10}`
	if _, err := ReadObserved([]byte(good)); err != nil {
		t.Fatalf("a well-formed report was refused: %v", err)
	}
	extra := `{"environment":"production","release":"r1","health":"ok","at":10,"secret":"leak"}`
	if _, err := ReadObserved([]byte(extra)); err == nil {
		t.Fatalf("a report with an extra field was accepted")
	}
}

// @obligation AC-6
// AC-6: a failure is a code, not free text; text with a space is refused.
func TestAc6FailureIsACodeNotText(t *testing.T) {
	if (ObservedState{Failure: "image_pull_backoff"}).Valid() != nil {
		t.Fatalf("a short code was refused")
	}
	if (ObservedState{Failure: "the image could not be pulled"}).Valid() == nil {
		t.Fatalf("free text passed as a failure")
	}
}

// @obligation AC-6
// AC-6: a call needs an idempotency key, the contract version and a body under the size limit.
func TestAc6CallNeedsKeyVersionAndSize(t *testing.T) {
	ok := Call{IdempotencyKey: "k", ContractVersion: ContractVersion, Body: []byte("x")}
	if err := ok.Valid(); err != nil {
		t.Fatalf("a good call was refused: %v", err)
	}
	if (Call{ContractVersion: ContractVersion, Body: []byte("x")}).Valid() == nil {
		t.Fatalf("a call with no idempotency key passed")
	}
	if (Call{IdempotencyKey: "k", ContractVersion: "99", Body: []byte("x")}).Valid() == nil {
		t.Fatalf("a call with the wrong contract version passed")
	}
	big := Call{IdempotencyKey: "k", ContractVersion: ContractVersion, Body: []byte(strings.Repeat("a", MaxBody+1))}
	if big.Valid() == nil {
		t.Fatalf("a call over the size limit passed")
	}
}

// @obligation AC-14
// AC-14: every observed-state field must match its fixed code, number, identifier or time pattern, so a free-form value
// in any field, a health code off the closed set, a negative number or a time before the epoch is refused.
func TestAc14RefusesAnyFreeFormField(t *testing.T) {
	good := ObservedState{Environment: "production", Release: "r1", Health: HealthOK, ConfigVersion: "v3", At: 10}
	if err := good.Valid(); err != nil {
		t.Fatalf("a codes-and-numbers report was refused: %v", err)
	}
	bad := map[string]ObservedState{
		"environment": {Environment: "acme corp secrets", Health: HealthOK},
		"release":     {Release: "release one", Health: HealthOK},
		"config":      {ConfigVersion: "the config for acme", Health: HealthOK},
		"health":      {Health: "running fine"},
		"number":      {Health: HealthOK, Runs: -1},
		"time":        {Health: HealthOK, At: -5},
	}
	for field, report := range bad {
		if report.Valid() == nil {
			t.Fatalf("a free-form %s field was accepted", field)
		}
	}
}

func TestReadObservedRefusesLongFailure(t *testing.T) {
	report := ObservedState{Failure: strings.Repeat("a", 65)}
	if report.Valid() == nil {
		t.Fatalf("an over-long failure code passed")
	}
}

func TestReadObservedRefusesTextFailure(t *testing.T) {
	report := `{"environment":"p","failure":"could not pull","at":1}`
	if _, err := ReadObserved([]byte(report)); err == nil {
		t.Fatalf("a text failure passed ReadObserved")
	}
}

func readContract(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(contractRoot, name)) //nolint:gosec // a fixed directory of this repository
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	return data
}

func observedSchema(t *testing.T) *schema.Schema {
	t.Helper()
	compiled, err := schema.CompileWithFormats("", readContract(t, "schema/protocol/observed-state.json"),
		readContract(t, "schema/common.json"))
	if err != nil {
		t.Fatalf("compiling observed-state: %v", err)
	}
	return compiled
}

func asJSONValue(t *testing.T, value any) any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

// chainObserved is an observed state carrying every observed-state 1.1.0 part.
func chainObserved() ObservedState {
	digest := "sha256:9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	return ObservedState{
		Environment: "env-1", Release: releaseR1, Health: HealthOK, At: 10, LastSeen: 10,
		Freshness: Freshness{
			IssuedAt: "2026-11-25T14:57:56Z", ExpiresAt: "2026-11-25T15:57:56Z", Nonce: "q2v7mF0xYp3LkT9wZbN4cA",
			Sequence: 2,
		},
		ContractVersion: ContractVersion,
		Refusals:        Refusals{Document: 1, Release: 2, Policy: 3, Approval: 4},
		TrustPolicy: &PolicySummary{Digest: digest, Sequence: 3, Counts: PolicyCounts{
			Keys: 4, People: 2, CIIdentities: 1, ReachPeople: 3, ReachDomains: 1, ReachSystems: 2,
		}},
		Build:   &BuildState{State: BuildFailed, ReleaseDigest: digest, Code: "builder-timeout"},
		Builder: &BuilderCounts{BuildsRun: 5, BuildsFailed: 1, QueueWaitSeconds: 12},
		VerifiedWhenLive: &LiveResult{
			ReleaseDigest: digest, CaseTests: CaseTestCounts{Passed: 3}, Attacks: AttackCounts{Held: 4}, At: 9,
		},
	}
}

// @obligation AC-36
// TestObservedChainPartsValidateAgainstObservedState110 proves the observed state the connector writes, with the trust
// policy summary, the release, policy and approval counters, the build, the builder counters and the live result,
// validates against observed-state 1.1.0, and that the 1.1.0 sample reads back to the same JSON.
func TestObservedChainPartsValidateAgainstObservedState110(t *testing.T) {
	compiled := observedSchema(t)
	written := chainObserved()
	if err := written.Valid(); err != nil {
		t.Fatalf("got %v for a well-formed 1.1.0 state, want it valid", err)
	}
	if problems := compiled.Validate(asJSONValue(t, written)); len(problems) > 0 {
		t.Fatalf("got the written state refused by observed-state 1.1.0: %v", problems)
	}
	sample := readContract(t, "conformance/samples/observed-state-policy-counts.json")
	read, err := ReadObserved(sample)
	if err != nil {
		t.Fatalf("got %v reading the 1.1.0 sample, want it read", err)
	}
	if problems := compiled.Validate(asJSONValue(t, read)); len(problems) > 0 {
		t.Fatalf("got the sample refused after a round trip: %v", problems)
	}
	if got, want := asJSONValue(t, read.TrustPolicy), asJSONValue(t, written.TrustPolicy); !reflect.DeepEqual(got, want) {
		t.Fatalf("got trust_policy %v, want %v", got, want)
	}
	failed := readContract(t, "conformance/samples/fail/observed-state-counts-as-string.json")
	if _, err := ReadObserved(failed); err == nil {
		t.Fatalf("got a count written as a string read, want it refused")
	}
}

// @obligation AC-36
// TestObservedChainPartsOutOfShapeAreRefused proves Valid refuses each observed-state 1.1.0 part out of its shape.
func TestObservedChainPartsOutOfShapeAreRefused(t *testing.T) {
	cases := map[string]func(*ObservedState){
		"a policy digest a writer would not write": func(o *ObservedState) { o.TrustPolicy.Digest = digestUpper },
		"a policy sequence of 0":                   func(o *ObservedState) { o.TrustPolicy.Sequence = 0 },
		"a policy sequence over 2^53-1":            func(o *ObservedState) { o.TrustPolicy.Sequence = maxSequence + 1 },
		"a negative policy count":                  func(o *ObservedState) { o.TrustPolicy.Counts.ReachSystems = -1 },
		"a build state off the closed set":         func(o *ObservedState) { o.Build.State = "done" },
		"a build digest a writer would not write":  func(o *ObservedState) { o.Build.ReleaseDigest = releaseR1 },
		"a build code that is text":                func(o *ObservedState) { o.Build.Code = "it broke" },
		"a negative builder count":                 func(o *ObservedState) { o.Builder.QueueWaitSeconds = -1 },
		"a live digest a writer would not write":   func(o *ObservedState) { o.VerifiedWhenLive.ReleaseDigest = "" },
		"a negative live count":                    func(o *ObservedState) { o.VerifiedWhenLive.Attacks.Failed = -1 },
		"a live time before the epoch":             func(o *ObservedState) { o.VerifiedWhenLive.At = -1 },
		"a negative release refusal count":         func(o *ObservedState) { o.Refusals.Release = -1 },
	}
	compiled := observedSchema(t)
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			state := chainObserved()
			change(&state)
			if err := state.Valid(); err == nil {
				t.Fatalf("got %s accepted, want it refused", name)
			}
			if len(compiled.Validate(asJSONValue(t, state))) == 0 {
				t.Fatalf("got %s accepted by the schema, want the Go check and the schema to agree", name)
			}
		})
	}
}

// @obligation AC-3
// @obligation AC-36
// TestTrustPolicyAlarmsInObservedState proves the trust policy summary carries expired and the last break glass as
// counts, times and a digest, leaves both out when there is nothing to raise, and Valid refuses a break glass digest a
// writer would not write or a negative break glass number.
func TestTrustPolicyAlarmsInObservedState(t *testing.T) {
	quiet, err := json.Marshal(chainObserved().TrustPolicy)
	if err != nil || strings.Contains(string(quiet), "expired") || strings.Contains(string(quiet), "break_glass") {
		t.Fatalf("got %s, want no alarm fields when nothing is raised", quiet)
	}
	state := chainObserved()
	state.TrustPolicy.Expired = true
	state.TrustPolicy.BreakGlass = &BreakGlassWarning{
		At: 10, Digest: state.TrustPolicy.Digest, BlockedUntil: 20, Warned: 2,
	}
	if err := state.Valid(); err != nil {
		t.Fatalf("got %v for a state with alarms, want it valid", err)
	}
	raw, _ := json.Marshal(state.TrustPolicy)
	if !strings.Contains(string(raw), `"expired":true`) || !strings.Contains(string(raw), `"blocked_until":20`) {
		t.Fatalf("got %s, want the alarms written", raw)
	}
	for name, change := range map[string]func(*BreakGlassWarning){
		"a break glass digest a writer would not write": func(g *BreakGlassWarning) { g.Digest = digestUpper },
		"a negative warned count":                       func(g *BreakGlassWarning) { g.Warned = -1 },
		"a break glass time before the epoch":           func(g *BreakGlassWarning) { g.At = -1 },
	} {
		refused := chainObserved()
		glass := *state.TrustPolicy.BreakGlass
		change(&glass)
		refused.TrustPolicy.BreakGlass = &glass
		if refused.Valid() == nil {
			t.Fatalf("got %s accepted, want it refused", name)
		}
	}
}

// roadObserved is an observed state carrying every runtime road block of observed-state 1.0.0.
func roadObserved() ObservedState {
	state := chainObserved()
	digest := state.TrustPolicy.Digest
	state.RoadBlocks = RoadBlocks{
		Limits:          &ObservedLimits{MaxEnvironments: 3, Environments: 2},
		RemovalsPending: &ObservedRemovals{Count: 1, EarliestFinalAt: 1_800_000_000},
		FixIt:           []ObservedFixIt{{Environment: envStaging, FailedTries: 2}},
		AIMark:          []ObservedAIMark{{Environment: envStaging, ReleasesByAI: 3}},
		TestEnvs: []ObservedTestEnv{
			{
				Environment: envStaging, HeldToday: 4, RunsToday: 80, Ceiling: 100, State: TestEnvWarning,
				FirstContact: []ObservedFirstContact{{Connection: "conn-1", Held: 1, Code: FirstContactHeld}},
			},
			{Environment: "qa", Ceiling: 1000, State: TestEnvOK},
		},
		Progress:  []ObservedProgress{{Environment: envStaging, ReleaseDigest: digest, Stage: "testing"}},
		Statement: &ObservedStatement{Sequence: 41, Digest: digest, AppliedAt: 1_800_000_000},
		C9Refused: &ObservedC9Refused{Fields: 1, Statements: 2, KeyRotations: 3},
	}
	return state
}

// @obligation UE-07
// TestUE07RoadBlocksValidateAgainstObservedState proves the runtime road blocks the connector writes validate against
// observed-state 1.0.0, read back through ReadObserved, write first_contact as a list even when empty, and are left
// out when the server has none.
func TestUE07RoadBlocksValidateAgainstObservedState(t *testing.T) {
	compiled := observedSchema(t)
	written := roadObserved()
	if err := written.Valid(); err != nil {
		t.Fatalf("got %v, want the road blocks valid", err)
	}
	if problems := compiled.Validate(asJSONValue(t, written)); len(problems) > 0 {
		t.Fatalf("got the road blocks refused by observed-state: %v", problems)
	}
	raw, err := json.Marshal(written)
	if err != nil || !strings.Contains(string(raw), `"first_contact":[]`) {
		t.Fatalf("got %s, %v, want an empty first_contact list", raw, err)
	}
	read, err := ReadObserved(raw)
	if err != nil || !reflect.DeepEqual(asJSONValue(t, read), asJSONValue(t, written)) {
		t.Fatalf("got %+v, %v, want the blocks back", read.RoadBlocks, err)
	}
	quiet, _ := json.Marshal(chainObserved())
	for _, block := range []string{
		"limits", "removals_pending", "fix_it", "ai_mark", "test_envs", "progress",
		`"statement"`, "c9_refused",
	} {
		if strings.Contains(string(quiet), block) {
			t.Fatalf("got %s in a state with no road blocks", block)
		}
	}
}

// @obligation UE-07
// TestUE07RoadBlocksOutOfShapeAreRefused proves Valid refuses each runtime road block out of its shape, as the
// observed-state schema does.
func TestUE07RoadBlocksOutOfShapeAreRefused(t *testing.T) {
	compiled := observedSchema(t)
	for name, change := range roadBlockCases() {
		t.Run(name, func(t *testing.T) {
			state := roadObserved()
			change(&state.RoadBlocks)
			if err := state.Valid(); err == nil {
				t.Fatalf("got %s accepted, want it refused", name)
			}
			if len(compiled.Validate(asJSONValue(t, state))) == 0 {
				t.Fatalf("got %s accepted by the schema, want the Go check and the schema to agree", name)
			}
		})
	}
}

// roadBlockCases are the road blocks out of their shape, each by the change that spoils a valid one.
func roadBlockCases() map[string]func(*RoadBlocks) {
	return map[string]func(*RoadBlocks){
		"a negative limit":          func(r *RoadBlocks) { r.Limits.Environments = -1 },
		"a negative removal time":   func(r *RoadBlocks) { r.RemovalsPending.EarliestFinalAt = -1 },
		"a fix-it name with spaces": func(r *RoadBlocks) { r.FixIt[0].Environment = "two words" },
		"a negative fix-it count":   func(r *RoadBlocks) { r.FixIt[0].FailedTries = -1 },
		"an AI mark name in capitals": func(r *RoadBlocks) {
			r.AIMark[0].Environment = "Staging"
		},
		"a ceiling over 1000":         func(r *RoadBlocks) { r.TestEnvs[0].Ceiling = 1001 },
		"a ceiling state off the set": func(r *RoadBlocks) { r.TestEnvs[0].State = "stopped" },
		"a test env name off shape":   func(r *RoadBlocks) { r.TestEnvs[0].Environment = "-qa" },
		"a first contact with a name": func(r *RoadBlocks) {
			r.TestEnvs[0].FirstContact[0].Connection = "jane@example.test x"
		},
		"a first contact code off the const": func(r *RoadBlocks) { r.TestEnvs[0].FirstContact[0].Code = "held" },
		"a negative held count":              func(r *RoadBlocks) { r.TestEnvs[0].FirstContact[0].Held = -1 },
		"too many first contacts": func(r *RoadBlocks) {
			r.TestEnvs[0].FirstContact = make([]ObservedFirstContact, 257)
			for i := range r.TestEnvs[0].FirstContact {
				r.TestEnvs[0].FirstContact[i] = ObservedFirstContact{Connection: "c", Code: FirstContactHeld}
			}
		},
		"a stage off the set":         func(r *RoadBlocks) { r.Progress[0].Stage = "done" },
		"a progress digest off shape": func(r *RoadBlocks) { r.Progress[0].ReleaseDigest = releaseR1 },
		"a progress name off shape":   func(r *RoadBlocks) { r.Progress[0].Environment = "" },
		"a statement sequence of 0":   func(r *RoadBlocks) { r.Statement.Sequence = 0 },
		"a statement digest off shape": func(r *RoadBlocks) {
			r.Statement.Digest = digestUpper
		},
		"a negative statement time": func(r *RoadBlocks) { r.Statement.AppliedAt = -1 },
		"a negative c9 count":       func(r *RoadBlocks) { r.C9Refused.KeyRotations = -1 },
		"too many fix-it rows": func(r *RoadBlocks) {
			r.FixIt = make([]ObservedFixIt, 52)
			for i := range r.FixIt {
				r.FixIt[i] = ObservedFixIt{Environment: envStaging}
			}
		},
	}
}
