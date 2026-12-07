package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/settings"
)

// @obligation AC-91
// TestAC91TheConnectorRefusesToStartWithNoFolderAndWritesAppliedSettingsToTheAppliedFolder proves the connector never
// keeps its files in the folder it was started in: with neither BAORI_CONNECTOR_DIR nor BAORI_CONNECTOR_STATE set,
// the wiring and the break-glass and passkey-code commands refuse with the sentence naming the setting, and with
// either set the folder is its own. The applied config versions go to BAORI_APPLIED_DIR, the folder the guard reads,
// made when it is missing, and to the connector's own folder only when it is not set, with one warning that the
// guard does not see them.
func TestAC91TheConnectorRefusesToStartWithNoFolderAndWritesAppliedSettingsToTheAppliedFolder(t *testing.T) {
	none := envFrom(map[string]string{})
	w := wiring{clock: chainClock{}, log: &bytes.Buffer{}, ctx: t.Context()}
	if _, err := w.wire(egret.Settings{Env: none, Store: &egret.MemoryStore{}}); !errors.Is(err, errNoFolder) {
		t.Fatalf("wiring with no folder gave %v", err)
	}
	glass := local{args: []string{"policy.json", "bundle.json"}, env: none, out: &bytes.Buffer{}, clock: chainClock{}}
	if err := breakGlass(t.Context(), glass); !errors.Is(err, errNoFolder) {
		t.Fatalf("break glass with no folder gave %v", err)
	}
	code := local{args: []string{personFlag, "ana"}, env: none, out: &bytes.Buffer{}, clock: chainClock{}}
	if err := passkeyCode(t.Context(), code); !errors.Is(err, errNoFolder) {
		t.Fatalf("a passkey code with no folder gave %v", err)
	}
	dir := t.TempDir()
	for _, values := range []map[string]string{
		{settings.ConnectorDirSetting: dir},
		{settings.ConnectorStateSetting: filepath.Join(dir, "state.json")},
		{settings.ConnectorDirSetting: dir, settings.ConnectorStateSetting: "/elsewhere/state.json"},
	} {
		if got, err := folderOf(envFrom(values)); err != nil || got != dir {
			t.Errorf("%v gave the folder %q (%v), want %q", values, got, err, dir)
		}
	}
	appliedIn(t, w, map[string]string{}, dir, dir)
	own, shared := t.TempDir(), filepath.Join(t.TempDir(), "applied")
	appliedIn(t, w, map[string]string{settings.AppliedDirSetting: shared}, own, shared)
	if _, err := os.Stat(filepath.Join(own, settings.AppliedFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the connector's own folder holds the applied versions: %v", err)
	}
}

// appliedIn fails the test unless the connector with the settings, over its own folder dir, writes an applied config
// version into want, and warned once that the guard does not see it exactly when no applied folder is set.
func appliedIn(t *testing.T, w wiring, values map[string]string, dir, want string) {
	t.Helper()
	logged := &bytes.Buffer{}
	w.log = logged
	parts, err := w.unblockOf(envFrom(values), dir)
	if err != nil {
		t.Fatal(err)
	}
	warned := strings.Count(logged.String(), noAppliedDir) == 1 && strings.Contains(logged.String(), "guard")
	if warned != (values[settings.AppliedDirSetting] == "") {
		t.Fatalf("with %v the connector logged %q", values, logged)
	}
	if err := parts.applied.Put(settings.Applied{Agent: "work", Environment: envProduction, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(want, settings.AppliedFile)); err != nil {
		t.Fatalf("with %v the applied versions are not in %s: %v", values, want, err)
	}
}
