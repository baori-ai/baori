package observe

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/fixit"
	"github.com/baori-ai/baori/runtime/internal/egret/policyfeed"
	roadseams "github.com/baori-ai/baori/runtime/internal/egret/seams"
)

const (
	stagingEnv        = "staging"
	demoEnv           = "demo"
	roadNameCanary    = "Priya Canary-Sharma"
	roadEmailCanary   = "road.canary@example.invalid"
	roadNumberCanary  = "+31611122233"
	roadCompanyCanary = "Canary Holdings BV"
	roadDigest        = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
)

// countsFile writes the guard's counts file with a warning in staging and two opaque connections.
func countsFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "counts.json")
	err := policyfeed.WriteCounts(path, policyfeed.Counts{
		Version: policyfeed.Version, WrittenAt: time.Unix(1_800_000_000, 0),
		Environments: map[string]policyfeed.EnvCounts{
			stagingEnv: {
				HeldToday: 4, RunsToday: 810, Ceiling: 1000, State: policyfeed.StateWarning,
				FirstContact: map[string]int{"conn-b": 1, "conn-a": 2, "conn-checked": 0},
			},
			demoEnv: {RunsToday: 3, Ceiling: 1000, State: policyfeed.StateOK},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// triesRows is the fix-it block of two environments with failed tries.
func triesRows(t *testing.T) func(context.Context) []egret.ObservedFixIt {
	t.Helper()
	tries, err := fixit.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{stagingEnv, stagingEnv, demoEnv} {
		if _, err := tries.Failed(t.Context(), name); err != nil {
			t.Fatal(err)
		}
	}
	return tries.Rows
}

// statementLog records one statement carrying a company state and a key id with a canary.
func statementLog(t *testing.T) roadseams.StatementLog {
	t.Helper()
	log := &roadseams.FakeStatementLog{}
	err := log.Record(t.Context(), roadseams.Statement{
		Sequence: 7, Digest: roadDigest, KeyID: roadNameCanary, IssuedAt: time.Unix(1_799_999_000, 0),
		CompanyState: roadCompanyCanary,
	})
	if err != nil {
		t.Fatal(err)
	}
	return log
}

// canaryPolicy is a policy with a limit and a key label holding a name, an email and a number.
func canaryPolicy() contract.TrustPolicy {
	return contract.TrustPolicy{
		Limits: &contract.TrustPolicyLimits{MaxEnvironments: 3},
		Environments: map[string]contract.TrustPolicyEnvironmentsValue{
			stagingEnv: {}, demoEnv: {}, "production": {},
		},
		Keys: []contract.TrustPolicyKeysItem{{Label: roadNameCanary + " " + roadEmailCanary + roadNumberCanary}},
	}
}

// fullRoad binds every part of the road, with a canary in every place a name, an email, a number or a company could
// sneak in: a key label, the reach, the statement's company state.
func fullRoad(t *testing.T) Road {
	t.Helper()
	policy := canaryPolicy()
	return Road{
		Policy: func(context.Context) (contract.TrustPolicy, bool) { return policy, true },
		Removals: func(context.Context) *egret.ObservedRemovals {
			return &egret.ObservedRemovals{Count: 1, EarliestFinalAt: 9}
		},
		Tries: triesRows(t),
		Marks: &roadseams.FakeDiffSource{Marks: map[string]roadseams.AIMark{
			stagingEnv: {Environment: stagingEnv, ReleasesByAI: 2}, demoEnv: {Environment: demoEnv},
		}},
		Environments: func(context.Context) []string { return []string{stagingEnv, demoEnv} },
		CountsPath:   countsFile(t),
		Stages: func(context.Context) []egret.ObservedProgress {
			return []egret.ObservedProgress{
				{Environment: stagingEnv, ReleaseDigest: roadDigest, Stage: string(roadseams.StageTesting)},
			}
		},
		Statements: statementLog(t),
		Refused: func(context.Context) *egret.ObservedC9Refused {
			return &egret.ObservedC9Refused{Fields: 1, Statements: 2}
		},
	}
}

// observeWith observes a state through an Observer over a road, or none.
func observeWith(t *testing.T, road roadseams.ObservedSources) egret.ObservedState {
	t.Helper()
	refusals := NewRefusals(clock{now: time.Unix(1, 0)}, &strings.Builder{}, sequence())
	observer := &Observer{Guard: fixedGuard{}, Refusals: refusals, Road: road}
	return observer.Observe(t.Context(), egret.ObservedState{Health: egret.HealthOK}, time.Unix(5, 0))
}

// @obligation UE-23
// TestUE23ObservedStateCarriesEveryRoadBlock proves the Observer collects each new block through the
// seams.ObservedSources it is given, and that each block holds what its part owns.
func TestUE23ObservedStateCarriesEveryRoadBlock(t *testing.T) {
	state := observeWith(t, fullRoad(t))
	if state.Limits == nil || *state.Limits != (egret.ObservedLimits{MaxEnvironments: 3, Environments: 3}) {
		t.Fatalf("got %+v, want the limits block", state.Limits)
	}
	if state.RemovalsPending == nil || state.RemovalsPending.Count != 1 {
		t.Fatalf("got %+v, want one pending removal", state.RemovalsPending)
	}
	if state.C9Refused == nil || state.C9Refused.Statements != 2 {
		t.Fatalf("got %+v, want the refused counts", state.C9Refused)
	}
	if state.Statement == nil || state.Statement.Sequence != 7 || state.Statement.AppliedAt != 1_799_999_000 {
		t.Fatalf("got %+v, want the last statement", state.Statement)
	}
}

// @obligation UE-23
// @obligation AC-31
// TestUE23FixItMarkAndProgressBlocks proves the fix-it counts, the AI mark and the progress stage are carried.
func TestUE23FixItMarkAndProgressBlocks(t *testing.T) {
	state := observeWith(t, fullRoad(t))
	wantTries := []egret.ObservedFixIt{{Environment: demoEnv, FailedTries: 1}, {Environment: stagingEnv, FailedTries: 2}}
	if len(state.FixIt) != 2 || state.FixIt[0] != wantTries[0] || state.FixIt[1] != wantTries[1] {
		t.Fatalf("got %+v, want %+v", state.FixIt, wantTries)
	}
	if len(state.AIMark) != 1 || state.AIMark[0] != (egret.ObservedAIMark{Environment: stagingEnv, ReleasesByAI: 2}) {
		t.Fatalf("got %+v, want the AI mark of staging alone", state.AIMark)
	}
	if len(state.Progress) != 1 || state.Progress[0].Stage != "testing" {
		t.Fatalf("got %+v, want the testing stage", state.Progress)
	}
}

// @obligation UE-23
// @obligation UE-34
// TestUE23TestEnvsComeFromTheCountsFile proves the test-environment block and its first-contact counts are read from
// the guard's counts file, sorted by name, each non-zero one with the code first-contact-held and a checked
// connection (count 0) left out.
func TestUE23TestEnvsComeFromTheCountsFile(t *testing.T) {
	envs := observeWith(t, fullRoad(t)).TestEnvs
	if len(envs) != 2 || envs[0].Environment != demoEnv || envs[1].RunsToday != 810 || envs[1].HeldToday != 4 ||
		envs[1].State != egret.TestEnvWarning || len(envs[1].FirstContact) != 2 {
		t.Fatalf("got %+v, want the counts of both test environments", envs)
	}
	first := egret.ObservedFirstContact{Connection: "conn-a", Held: 2, Code: egret.FirstContactHeld}
	if envs[1].FirstContact[0] != first {
		t.Fatalf("got %+v, want %+v first", envs[1].FirstContact[0], first)
	}
}

var phonePattern = regexp.MustCompile(`\+\d{6,}`)

// @obligation UE-23
// @obligation AC-33
// TestUE23NoEmailNumberOrNameIsSerialized is the canary test: with a name, an email, a number to call and a company
// planted in every part the blocks read from, none of them appears in the serialized observed state, and every block
// is there.
func TestUE23NoEmailNumberOrNameIsSerialized(t *testing.T) {
	raw, err := json.Marshal(observeWith(t, fullRoad(t)))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, canary := range []string{
		roadNameCanary, "Priya", "Sharma", roadEmailCanary, roadNumberCanary, roadCompanyCanary, "example.invalid", "@",
	} {
		if strings.Contains(text, canary) {
			t.Fatalf("got %q serialized in %s", canary, text)
		}
	}
	if phonePattern.MatchString(text) {
		t.Fatalf("got a number to call serialized in %s", text)
	}
	for _, block := range []string{
		"limits", "removals_pending", "fix_it", "ai_mark", "test_envs", "progress", "statement", "c9_refused",
	} {
		if !strings.Contains(text, `"`+block+`"`) {
			t.Fatalf("got no %s block in %s", block, text)
		}
	}
}

// @obligation UE-23
// TestUE23AnUnboundPartLeavesItsBlockOut proves a Road with nothing bound, a missing counts file, a policy with no
// limits and an empty statement log leave every block out, and an Observer with no Road adds none.
func TestUE23AnUnboundPartLeavesItsBlockOut(t *testing.T) {
	blocks := roadseams.BlocksOf(t.Context(), Road{
		Policy:       func(context.Context) (contract.TrustPolicy, bool) { return contract.TrustPolicy{}, true },
		Statements:   &roadseams.FakeStatementLog{},
		CountsPath:   filepath.Join(t.TempDir(), "none.json"),
		Marks:        &roadseams.FakeDiffSource{},
		Environments: func(context.Context) []string { return []string{stagingEnv} },
	})
	if raw, _ := json.Marshal(blocks); string(raw) != "{}" {
		t.Fatalf("got %s, want no block", raw)
	}
	unheld := Road{Policy: func(context.Context) (contract.TrustPolicy, bool) { return canaryPolicy(), false }}
	if roadseams.BlocksOf(t.Context(), unheld).Limits != nil {
		t.Fatal("got limits from a policy that is not held")
	}
	if raw, _ := json.Marshal(roadseams.BlocksOf(t.Context(), Road{})); string(raw) != "{}" {
		t.Fatalf("got %s, want no block from an empty Road", raw)
	}
	if state := observeWith(t, nil); state.Limits != nil || state.FixIt != nil {
		t.Fatal("got a block with no Road bound")
	}
}

// @obligation UE-23
// TestUE23ACountsFileThatDoesNotReadLeavesTheBlockOut proves a damaged counts file leaves test_envs out rather than
// inventing counts.
func TestUE23ACountsFileThatDoesNotReadLeavesTheBlockOut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "counts.json")
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if envs := (Road{CountsPath: path}).TestEnvs(t.Context()); envs != nil {
		t.Fatalf("got %+v from a damaged file", envs)
	}
	if envs := (Road{}).TestEnvs(t.Context()); envs != nil {
		t.Fatalf("got %+v with no file named", envs)
	}
}
