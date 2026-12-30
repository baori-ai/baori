package compiled_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/compiled"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
)

func discard() *slog.Logger { return slog.New(slog.DiscardHandler) }

func TestAc9TheGuardLoadsTheConnectionsFileAndHoldsNoneWhenItIsMissing(t *testing.T) {
	folder := t.TempDir()
	file := filepath.Join(folder, "connections.json")
	text := `{"format":1,"connections":{"carrier":` +
		`{"driver":"http","settings":{},"env":[],"hosts":["api.carrier.example"]}}}`
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatalf("writing: %v", err)
	}
	table := compiled.Connections(file, true, discard())
	if table == nil || !table.Allows("carrier", "api.carrier.example") {
		t.Fatalf("the compiled hosts must reach the engine, got %+v", table)
	}
	if table := compiled.Connections(filepath.Join(folder, "missing.json"), true, discard()); table != nil {
		t.Fatalf("a missing file must hold no connections, got %+v", table)
	}
}

func TestTheGuardLoadsTheToolsFileAndHoldsNoneWhenItCannotBeRead(t *testing.T) {
	folder := t.TempDir()
	file := filepath.Join(folder, "tools.json")
	text := `{"format":1,"tools":{"tracker/create-issue":{"connection":"tracker","source":"mcp","access":"write",` +
		`"name":"create_issue","description":"Opens an issue.","input":{"type":"object"},"output":{"type":"object"},` +
		`"hash":"sha256:70cc50da46e047afb0a683b67cc1d42abd1ab43161248901ff36c567450f5439"}}}`
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatalf("writing: %v", err)
	}
	table := compiled.Tools(file, true, discard())
	if _, ok := table.Find("tracker/create-issue"); !ok {
		t.Fatalf("the compiled tools must reach the engine, got %+v", table)
	}
	missing := filepath.Join(folder, "missing.json")
	if table := compiled.Tools(missing, true, discard()); table == nil || len(table.Tools) != 0 {
		t.Fatalf("a missing file must be the empty table, got %+v", table)
	}
	if table := compiled.Tools(folder, true, discard()); table != nil {
		t.Fatalf("a file that cannot be read must hold no tools, got %+v", table)
	}
}

type worker struct{ err error }

func (w worker) Health(context.Context) error { return w.err }

type plans struct{ err error }

func (p plans) Reload() error { return p.err }

func TestTheGuardSaysWhenTheWorkerDoesNotAnswerAndRefusesPlansItCannotRead(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	compiled.CheckWorker(t.Context(), worker{}, "http://worker", logger)
	if logs.Len() != 0 {
		t.Fatalf("a worker that answers logged %s", logs.String())
	}
	compiled.CheckWorker(t.Context(), worker{err: errors.New("refused")}, "http://worker", logger)
	if text := logs.String(); !strings.Contains(text, "the worker does not answer") ||
		!strings.Contains(text, "http://worker") {
		t.Fatalf("logs %s", logs.String())
	}
	if err := compiled.Reloaded(plans{}); err != nil {
		t.Fatalf("plans that read gave %v", err)
	}
	if err := compiled.Reloaded(plans{err: errors.New("broken")}); err == nil ||
		!strings.Contains(err.Error(), "guard serve: broken") {
		t.Fatalf("plans that cannot be read gave %v", err)
	}
}

func TestTheLanesSettingIsReadByItsName(t *testing.T) {
	if _, err := compiled.Lanes(slice.LanesShuffled); err != nil {
		t.Fatalf("shuffled lanes gave %v", err)
	}
	if _, err := compiled.Lanes("sideways"); err == nil {
		t.Fatal("an unknown lanes setting must be refused")
	}
}

func TestAC56ThePaceOfTheImageIsLoggedAndAFileThatCannotBeUsedStopsTheStart(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	file := filepath.Join("..", "..", "..", "..", "docker", "runtime", "slice-policy.json")
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("AC-56 the image has no policy: %v", err)
	}
	dials, err := compiled.Dials(file, logger)
	if err != nil || dials.Lanes < 1 || !strings.Contains(logs.String(), "slice-policy.json") {
		t.Fatalf("AC-56 the image's own policy gave %+v, %v and logged %s", dials, err, logs.String())
	}
	logs.Reset()
	broken := filepath.Join(t.TempDir(), "slice-policy.json")
	if err := os.WriteFile(broken, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := compiled.Dials(broken, logger); err == nil || logs.Len() != 0 {
		t.Fatalf("AC-56 a policy that does not read gave %v and logged %s", err, logs.String())
	}
}
