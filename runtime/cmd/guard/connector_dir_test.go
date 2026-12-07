package main

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/settings"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// startLog wires unblocked with the settings and gives what it logged.
func startLog(t *testing.T, values map[string]string, dev bool) string {
	t.Helper()
	logged, _ := started(t, values, dev)
	return logged
}

// started wires unblocked with the settings and gives what it logged and the options it set.
func started(t *testing.T, values map[string]string, dev bool) (string, engine.Options) {
	t.Helper()
	var logged bytes.Buffer
	s := serving{
		options: serveOptions{dev: dev}, logger: slog.New(slog.NewTextHandler(&logged, nil)),
		env: func(name string) string { return values[name] },
	}
	o := unblocked(engine.Options{}, s)
	if o.AdmitPlan == nil {
		t.Fatal("no admission was set")
	}
	return logged.String(), o
}

// @obligation AC-91
// TestAC91AGuardWithNoConnectorFolderSaysTheAppliedSettingsAndDailyLimitAreOff proves a guard that starts with neither
// BAORI_CONNECTOR_DIR nor BAORI_CONNECTOR_STATE logs one plain warning naming the setting to set, while a guard with
// either set, or a dev guard, logs none and the connector folder is read as the connector reads it.
func TestAC91AGuardWithNoConnectorFolderSaysTheAppliedSettingsAndDailyLimitAreOff(t *testing.T) {
	logged := startLog(t, nil, false)
	if strings.Count(logged, "level=WARN") != 1 || !strings.Contains(logged, "daily run limit are off") ||
		!strings.Contains(logged, settings.ConnectorDirSetting) {
		t.Fatalf("a guard with no connector folder logged %q", logged)
	}
	dir := t.TempDir()
	for _, values := range []map[string]string{
		{settings.ConnectorDirSetting: dir}, {settings.ConnectorStateSetting: dir + "/state.json"},
	} {
		if logged := startLog(t, values, false); strings.Contains(logged, "level=WARN") {
			t.Errorf("a guard with %v logged %q", values, logged)
		}
		if got := settings.ConnectorDir(func(name string) string { return values[name] }); got != dir {
			t.Errorf("%v gave the folder %q, want %q", values, got, dir)
		}
	}
	if logged := startLog(t, nil, true); logged != "" {
		t.Errorf("a dev guard logged %q", logged)
	}
}

// @obligation AC-13
// TestAC13AGuardWithAConnectorFolderGivesBackARunItCouldNotRecord proves the guard tells the engine how to give back
// the day's count of a run it admitted and could not record when it counts runs, and gives nothing back when it does
// not; giving back a run of an agent with nothing counted leaves no count behind.
func TestAC13AGuardWithAConnectorFolderGivesBackARunItCouldNotRecord(t *testing.T) {
	dir := t.TempDir()
	logged, o := started(t, map[string]string{settings.ConnectorDirSetting: dir}, false)
	if o.Unadmit == nil {
		t.Fatalf("a guard with a connector folder gives nothing back; logged %q", logged)
	}
	o.Unadmit(&plan.Plan{Agent: customerAgent})
	if _, err := os.Stat(filepath.Join(dir, settings.DailyFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("giving back with nothing counted left %v", err)
	}
	if _, o := started(t, nil, false); o.Unadmit != nil {
		t.Fatal("a guard that counts no runs gives runs back")
	}
}
