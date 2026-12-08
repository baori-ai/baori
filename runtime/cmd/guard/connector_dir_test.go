package main

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/unblockwire"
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
		options: serveOptions{Dev: dev}, logger: slog.New(slog.NewTextHandler(&logged, nil)),
		env: func(name string) string { return values[name] },
	}
	o := unblocked(engine.Options{}, s)
	if o.AdmitPlan == nil {
		t.Fatal("no admission was set")
	}
	return logged.String(), o
}

// @obligation AC-91
// TestAC91AGuardWithNoAppliedFolderSaysTheAppliedSettingsAndDailyLimitAreOff proves a guard that starts with no
// BAORI_APPLIED_DIR logs one plain warning naming the setting to set, even with the connector's own folder set, which
// it never reads; a guard with an applied folder and no state folder of its own says its count is kept in memory; a
// guard with both, or a dev guard, logs none.
func TestAC91AGuardWithNoAppliedFolderSaysTheAppliedSettingsAndDailyLimitAreOff(t *testing.T) {
	for _, values := range []map[string]string{nil, {settings.ConnectorDirSetting: t.TempDir()}} {
		logged, o := started(t, values, false)
		warnedOnce(t, logged, settings.AppliedDirSetting)
		if !strings.Contains(logged, "daily run limit are off") || o.Settle != nil || o.Unadmit != nil {
			t.Fatalf("a guard with %v logged %q", values, logged)
		}
	}
	applied := map[string]string{settings.AppliedDirSetting: t.TempDir()}
	warnedOnce(t, startLog(t, applied, false), settings.GuardStateSetting)
	applied[settings.GuardStateSetting] = t.TempDir()
	if logged := startLog(t, applied, false); strings.Contains(logged, "level=WARN") {
		t.Errorf("a guard with both folders logged %q", logged)
	}
	if logged := startLog(t, nil, true); logged != "" {
		t.Errorf("a dev guard logged %q", logged)
	}
	if !strings.Contains(unblockwire.NoAppliedDir, "read-only") {
		t.Errorf("the warning does not say the folder is mounted read-only: %q", unblockwire.NoAppliedDir)
	}
}

// warnedOnce fails the test unless the guard logged exactly one warning, naming the setting.
func warnedOnce(t *testing.T, logged, setting string) {
	t.Helper()
	if strings.Count(logged, "level=WARN") != 1 || !strings.Contains(logged, setting) {
		t.Fatalf("want one warning naming %s, logged %q", setting, logged)
	}
}

// @obligation AC-13
// TestAC13AGuardWithAnAppliedFolderGivesBackARunItCouldNotRecord proves the guard tells the engine how to give back
// the day's count of a run it admitted and could not record when it counts runs, and gives nothing back when it does
// not; what it is handed back is only the count's token, so anything else gives nothing back, and the count lives in
// the guard's state folder, never the applied folder.
func TestAC13AGuardWithAnAppliedFolderGivesBackARunItCouldNotRecord(t *testing.T) {
	applied, state := t.TempDir(), t.TempDir()
	logged, o := started(t, map[string]string{
		settings.AppliedDirSetting: applied, settings.GuardStateSetting: state,
	}, false)
	if o.Unadmit == nil {
		t.Fatalf("a guard with an applied folder gives nothing back; logged %q", logged)
	}
	o.Unadmit(&plan.Plan{Agent: customerAgent})
	o.Unadmit(settings.DailyToken{Agent: customerAgent, Day: "2026-12-07"})
	for _, dir := range []string{applied, state} {
		if _, err := os.Stat(filepath.Join(dir, settings.DailyFile)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("giving back with nothing counted left %v in %s", err, dir)
		}
	}
	if spent, err := o.AdmitPlan(&plan.Plan{Agent: customerAgent}); spent != nil || err != nil {
		t.Fatalf("an agent with no applied version spent %v (%v)", spent, err)
	}
	if _, o := started(t, nil, false); o.Unadmit != nil {
		t.Fatal("a guard that counts no runs gives runs back")
	}
}
