package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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
	for _, name := range []string{envProduction, "staging"} {
		if result, code, _ := b.run(t, b.args("--environment", name, policyFlag, drivertest.Digest(50))); code != 0 {
			t.Fatalf("deploying %s gave %+v", name, result)
		}
	}
	before, _ := records(t, b)
	started := len(b.seen())
	result, code, _ := b.run(t, b.args("--environment", "staging", "--remove"))
	if code != 0 || !result.OK || result.Step != StepRemove || len(result.KeptData) == 0 ||
		!strings.Contains(result.Message, "kept") {
		t.Fatalf("the removal gave %d %+v, want staging removed with its data kept and listed", code, result)
	}
	after, text := records(t, b)
	if strings.Contains(text, "staging") {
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
	result, code, _ := b.run(t, append(awsArgs(), "--environment", "staging", "--remove"))
	if code != exitRefused || result.Code != CodeRemoveUnsupported || result.Recover == "" || len(fake.installs) != 0 {
		t.Fatalf("an AWS removal gave %d %+v, want it refused with a next step", code, result)
	}
}
