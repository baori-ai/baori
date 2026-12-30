package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// @obligation AC-100
// TestAC100GuardPinsPrintsWhatTheRunsOfItsStoreNeed runs the command on a store with one waiting run of a release.
func TestAC100GuardPinsPrintsWhatTheRunsOfItsStoreNeed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "guard.db")
	s := eventServing(t, path)
	digest := "sha256:" + strings.Repeat("c4", 32)
	s.env = func(key string) string {
		return map[string]string{"BAORI_RELEASE_DIGEST": digest, "AWS_LAMBDA_FUNCTION_VERSION": "3"}[key]
	}
	opened, err := startStore(t.Context(), &s)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 28, 8, 15, 0, 0, time.UTC)
	if err := storeOf(s).CreateRun(store.Run{ID: "run_secret", Status: store.RunWaiting, Created: at}); err != nil {
		t.Fatal(err)
	}
	run, _, err := opened.LoadRun("run_secret")
	if want := (store.Origin{ReleaseDigest: digest, FunctionVersion: "3", SchemaVersion: 14}); err != nil ||
		run.Origin != want {
		t.Fatalf("AC-100 the run started on %+v, %v, want %+v", run.Origin, err, want)
	}
	_ = opened.Close()
	wantPins(t, digest, path)
	for _, args := range [][]string{{"--no-such-flag"}, {"--store="}} {
		if err := runPinsWith(args); err == nil {
			t.Errorf("guard pins %v was taken", args)
		}
	}
}

func wantPins(t *testing.T, digest, path string) {
	t.Helper()
	var out bytes.Buffer
	if err := runPins(t.Context(), []string{"--store=" + path, "--store-config=" + storeChoice}, &out); err != nil {
		t.Fatal(err)
	}
	want := `{"contract_version":"1","more":false,"releases":[{"oldest_started_at":"2026-12-28T08:15:00Z",` +
		`"release_digest":"` + digest + `","runs":1}]}` + "\n"
	if out.String() != want {
		t.Fatalf("AC-100 guard pins printed %s, want %s", out.String(), want)
	}
}

func runPinsWith(args []string) error { return run(append([]string{pinsCommandName}, args...)) }
