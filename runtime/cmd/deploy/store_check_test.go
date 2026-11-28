package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	awsdriver "github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
)

// TestMain points the declared store at a fixture project that declares the Data API store, so every AWS deploy test
// deploys a Lambda image that may be deployed; the AC-8 tests point it elsewhere.
func TestMain(m *testing.M) {
	storeFiles.store = filepath.Join("testdata", "datastore", "store.json")
	storeFiles.connections = filepath.Join("testdata", "datastore", "connections.json")
	os.Exit(m.Run())
}

// declare points the declared store at the given files for one test.
func declare(t *testing.T, store, connections string) {
	t.Helper()
	kept := storeFiles
	storeFiles.store, storeFiles.connections = store, connections
	t.Cleanup(func() { storeFiles = kept })
}

// reached counts each time deploy built the AWS driver, the first step that could change anything.
func reached(b *bench) *int {
	count := 0
	inner := b.deps.Targets["aws"]
	b.deps.Targets["aws"] = func(o Options) (drivers.Driver, error) {
		count++
		return inner(o)
	}
	return &count
}

// @obligation AC-8
// Covers AC-8
func TestAC8LambdaWithoutDurableStoreIsRefusedAtDeploy(t *testing.T) {
	dir := t.TempDir()
	postgres := filepath.Join(dir, "postgres.json")
	writeFile(t, postgres, `{"format":1,"connections":{"runs":{"driver":"postgres","settings":{},`+
		`"env":[{"setting":"url","key":"DB_URL","fallback":false}]}}}`)
	declaredRuns := filepath.Join(dir, "store.json")
	writeFile(t, declaredRuns, `{"store":1,"connection":"runs"}`)
	cases := []struct{ name, store, connections, names string }{
		{"no store declared", filepath.Join(dir, "missing.json"), storeFiles.connections, "declares no store"},
		{"the store is not on the Data API", declaredRuns, postgres, `"postgres", not dataapi`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			declare(t, c.store, c.connections)
			checkRefused(t, c.names)
		})
	}
}

// checkRefused runs an AWS deploy and checks it was refused for its store, in one sentence naming what is missing
// and the config key, before it reached the target.
func checkRefused(t *testing.T, names string) {
	t.Helper()
	b, fake := awsBench(t)
	calls := reached(b)
	result, code, _ := b.run(t, awsArgs())
	if code != exitRefused || result.Code != CodeNoDurableStore || result.Step != StepStore {
		t.Fatalf("a Lambda image with no durable store gave %d %+v, want the store refusal", code, result)
	}
	if *calls != 0 || len(fake.installs) != 0 {
		t.Fatalf("the refused deploy reached the target %d times and installed %v", *calls, fake.installs)
	}
	for _, want := range []string{names, "declare the Data API store in config/store.ts", "the store key"} {
		if !strings.Contains(result.Message, want) {
			t.Fatalf("the refusal %q does not say %q", result.Message, want)
		}
	}
	if strings.Contains(result.Message, ". ") || result.Recover != noStoreRecover {
		t.Fatalf("the refusal is not one sentence with its next step: %+v", result)
	}
}

// @obligation AC-8
// Covers AC-8
func TestAC8AnEstimateARemovalAndTheServerAreNotCheckedForTheStore(t *testing.T) {
	declare(t, filepath.Join(t.TempDir(), "missing.json"), storeFiles.connections)
	for _, f := range []Flags{
		{Target: awsdriver.Target, Estimate: true}, {Target: awsdriver.Target, Remove: true}, {Target: "server"},
	} {
		if err := checkLambdaStore(f); err != nil {
			t.Fatalf("%+v was checked for the store: %v", f, err)
		}
	}
	if err := checkLambdaStore(Flags{Target: awsdriver.Target}); err == nil {
		t.Fatal("an AWS deploy with no declared store was not refused")
	}
}

func TestADeclaredDataAPIStoreIsDeployed(t *testing.T) {
	b, fake := awsBench(t)
	if result, code, _ := b.run(t, awsArgs()); code != 0 || !result.OK || len(fake.installs) != 2 {
		t.Fatalf("a Lambda image with the Data API store gave %d %+v, installed %v", code, result, fake.installs)
	}
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}
