package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

// records reads the server state deploy keeps and gives each environment's record as JSON, by name.
func records(t *testing.T, b *bench) (map[string]string, string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(b.dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var state struct {
		Environments map[string]json.RawMessage `json:"environments"`
	}
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for id, record := range state.Environments {
		out[id] = string(record)
	}
	return out, string(data)
}

// @obligation AC-19
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC19RemovingOneEnvironmentLeavesNothingNamingItAndTheOtherUntouched(t *testing.T) {
	b := newBench(t)
	for _, name := range []string{envProduction, stagingName} {
		if result, code, _ := b.run(t, b.args("--environment", name, policyFlag, drivertest.Digest(50))); code != 0 {
			t.Fatalf("deploying %s gave %+v", name, result)
		}
	}
	before, _ := records(t, b)
	started := len(b.seen())
	result, code, _ := b.run(t, b.args("--environment", stagingName, "--remove"))
	if code != 0 || !result.OK || result.Step != StepRemove || len(result.KeptData) == 0 ||
		!strings.Contains(result.Message, "kept") {
		t.Fatalf("the removal gave %d %+v, want staging removed with its data kept and listed", code, result)
	}
	after, text := records(t, b)
	if strings.Contains(text, stagingName) {
		t.Fatalf("the state still names staging: %s", text)
	}
	for id, record := range after {
		if before[id] != record {
			t.Fatalf("the removal changed %s: %s, was %s", id, record, before[id])
		}
	}
	if len(after) != 2 || len(before) != 4 {
		t.Fatalf("the state holds %d environments, was %d; want production and its connector left", len(after),
			len(before))
	}
	stops := b.seen()[started:]
	if len(stops) != 2 || slices.ContainsFunc(stops, func(call string) bool { return !strings.HasPrefix(call, "stop ") }) {
		t.Fatalf("the removal asked the engine %v, want the two staging containers stopped", stops)
	}
}

// @obligation AC-19
func TestAC19ATargetThatCannotRemoveForGoodSaysSoAndChangesNothing(t *testing.T) {
	b, fake := awsBench(t)
	b.deps.Targets[TargetAzure] = func(Options) (drivers.Driver, error) { return struct{ drivers.Driver }{fake}, nil }
	for _, key := range []string{"AZURE_TENANT_ID", "AZURE_CLIENT_ID", "AZURE_CLIENT_SECRET", "AZURE_SUBSCRIPTION_ID"} {
		b.env[key] = "11111111-2222-3333-4444-555555555555"
	}
	args := []string{targetFlag, TargetAzure, flagRegion, "westeurope", flagCredentials, "env"}
	result, code, _ := b.run(t, append(args, "--environment", stagingName, "--remove"))
	if code != exitRefused || result.Code != CodeRemoveUnsupported || result.Recover == "" || len(fake.installs) != 0 {
		t.Fatalf("an Azure removal gave %d %+v, want it refused with a next step", code, result)
	}
}

// @obligation AC-97
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC97OnAWSARemovalWaitsForRunsTakesBothPartsAndAttachesNothing(t *testing.T) {
	b, fake := awsBench(t)
	remove := append(awsArgs(), "--environment", stagingName, "--remove")
	if result, code, _ := b.run(t, remove); code != exitRefused || result.Code != CodeNoEnvironment {
		t.Fatalf("AC-97 a removal of nothing gave %d %+v", code, result)
	}
	fake.there = []string{stagingName, "staging-connector"}
	fake.waiting = &drivers.RunsWaitingError{Runs: 3, Oldest: waitingSince}
	result, code, _ := b.run(t, remove)
	if code != exitRefused || result.Code != "gate-runs-waiting" || !strings.Contains(result.Message, "3 not finished") ||
		!strings.Contains(result.Message, waitingSince) || !strings.Contains(result.Recover, "no way to force") {
		t.Fatalf("AC-97 a removal under waiting runs gave %d %+v", code, result)
	}
	fake.waiting = nil
	result, code, _ = b.run(t, remove)
	if code != 0 || len(result.KeptData) != 2 || !slices.Equal(fake.removed, fake.there) || len(fake.installs) != 0 {
		t.Fatalf("AC-97 the removal gave %d %+v and took %v", code, result, fake.removed)
	}
	fake.waiting = errors.New("lambda refused")
	if result, _, _ := b.run(t, remove); result.Code != CodeFailed {
		t.Fatalf("AC-97 a removal the cloud failed gave %+v", result)
	}
}

// @obligation AC-108
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC108TheImageReportNamesWhatNeedsEachImageAndChangesNothing(t *testing.T) {
	b, fake := awsBench(t)
	report := append(awsArgs(), "--environment", stagingName, "--images", "--approved", "sha256:a,sha256:b")
	if result, code, _ := b.run(t, report); code != exitRefused || result.Code != CodeNoEnvironment {
		t.Fatalf("AC-108 a report on nothing gave %d %+v", code, result)
	}
	fake.there = []string{stagingName}
	fake.images = []drivers.Image{{Digest: "sha256:a", Needed: drivers.NeededLive}, {Digest: "sha256:c"}}
	result, code, _ := b.run(t, report)
	if code != 0 || len(result.Images) != 2 || result.Images[0].Needed != "live" || result.Images[1].Needed != "" {
		t.Fatalf("AC-108 the report gave %d %+v", code, result)
	}
	if !slices.Equal(fake.approved, []string{"sha256:a", "sha256:b"}) || len(fake.installs)+len(fake.removed) != 0 {
		t.Fatalf("AC-108 asked with %v, installed %v, removed %v", fake.approved, fake.installs, fake.removed)
	}
	unread := append(awsArgs(), "--environment", stagingName, "--images")
	if _, code, _ := b.run(t, unread); code != 0 || fake.approved != nil {
		t.Fatalf("AC-108 releases nobody read were given as %v", fake.approved)
	}
	fake.waiting = errors.New("lambda refused")
	if result, _, _ := b.run(t, report); result.Code != CodeFailed {
		t.Fatalf("AC-108 a report the cloud failed gave %+v", result)
	}
}

// stagingName is the environment the removals and the image report name.
const stagingName = "staging"

// waitingSince is when the oldest waiting run of these tests started.
const waitingSince = "2026-12-28T08:15:00Z"
