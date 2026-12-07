package main

import (
	"bytes"
	"errors"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/settings"
)

// @obligation AC-91
// TestAC91TheConnectorRefusesToStartWithNoFolderAndReadsTheFolderAsTheGuardDoes proves the connector never keeps its
// files in the folder it was started in: with neither BAORI_CONNECTOR_DIR nor BAORI_CONNECTOR_STATE set, the wiring
// and the break-glass and passkey-code commands refuse with the sentence naming the setting, and with either set the
// folder is the one the guard reads.
func TestAC91TheConnectorRefusesToStartWithNoFolderAndReadsTheFolderAsTheGuardDoes(t *testing.T) {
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
}
