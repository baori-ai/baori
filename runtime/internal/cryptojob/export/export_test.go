package export

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
)

//nolint:gocyclo // one scenario, read top to bottom
func TestExportWritesTheKeysOwnerOnlyAfterPresenceAndLogsIDsOnly(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Join(t.TempDir(), "crypto", "exports")
	path, err := Export(context.Background(), f.store, []byte("signed-by-ops@example"), present("ops@example"), dir,
		"keys.json", f.log)
	if err != nil || path != filepath.Join(dir, "keys.json") {
		t.Fatalf("the export gave %q %v, want the file inside the exports folder", path, err)
	}
	if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("the exports folder mode is %v (%v), want 0700", info.Mode().Perm(), err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the export file mode is %v (%v), want 0600", info.Mode().Perm(), err)
	}
	body, _ := os.ReadFile(path) //nolint:gosec // the test's own temp file
	var file File
	if err := json.Unmarshal(body, &file); err != nil || file.Format != Format || file.ExportedBy != "ops@example" {
		t.Fatalf("the export file is %+v (%v)", file, err)
	}
	if len(file.Keys) != 2 {
		t.Fatalf("exported %d keys, want 2", len(file.Keys))
	}
	for _, k := range file.Keys {
		if !bytes.Equal(k.Material, f.material[k.ID]) {
			t.Fatalf("key %s was exported with other material", k.ID)
		}
	}
	if len(f.logs) != 1 || f.logs[0].event != EventExported || f.logs[0].who != "ops@example" ||
		len(f.logs[0].ids) != 2 {
		t.Fatalf("the log is %+v, want one export event naming who and two key ids", f.logs)
	}
	for _, l := range f.logs {
		f.noMaterialIn(t, l.event+l.who+string(cryptojobIDs(l.ids)))
	}
}

func TestExportRefusesAFailedPresenceCheckAndLogsTheAttempt(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "keys.json")
	for _, verify := range []func([]byte) (string, error){present("ops@example"), nil} {
		_, err := Export(context.Background(), f.store, []byte("forged"), verify, dir, "keys.json", f.log)
		if !errors.Is(err, ErrPresence) {
			t.Fatalf("a failed presence check gave %v, want ErrPresence", err)
		}
		f.noMaterialIn(t, err.Error())
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("a refused export wrote a file")
	}
	if len(f.logs) != 2 || f.logs[0].event != EventRefused || len(f.logs[0].ids) != 0 {
		t.Fatalf("the log is %+v, want two refused attempts with no key ids", f.logs)
	}
}

func TestExportRefusesAnExistingPathAndNeverReplacesIt(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "keys.json")
	if err := os.WriteFile(path, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	asked := false
	verify := func(b []byte) (string, error) { asked = true; return present("ops@example")(b) }
	_, err := Export(context.Background(), f.store, []byte("signed-by-ops@example"), verify, dir, "keys.json", f.log)
	if !errors.Is(err, ErrExists) || asked {
		t.Fatalf("an existing path gave %v (presence asked %v), want ErrExists before presence", err, asked)
	}
	if body, _ := os.ReadFile(path); string(body) != "mine" { //nolint:gosec // the test's own temp file
		t.Fatal("the existing file was changed")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if err := write(root, "keys.json", File{}); !errors.Is(err, ErrExists) {
		t.Fatalf("an exclusive create over an existing file gave %v, want ErrExists", err)
	}
}

func TestExportRefusesWithoutMaterialOrKeysAndNamesKeyIDsOnly(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	materialOf = func(k keystore.Key) ([]byte, error) {
		return nil, errors.Join(ErrMaterial, errors.New("key "+string(k.ID)))
	}
	_, err := Export(context.Background(), f.store, []byte("signed-by-a"), present("a"), dir, "a", nil)
	if !errors.Is(err, ErrMaterial) {
		t.Fatalf("no material reader gave %v, want ErrMaterial", err)
	}
	f.noMaterialIn(t, err.Error())
	empty := keystore.Open(keystore.Memory())
	_, err = Export(context.Background(), empty, []byte("signed-by-a"), present("a"), dir, "b", f.log)
	if !errors.Is(err, ErrNoKeys) {
		t.Fatalf("an empty store gave %v, want ErrNoKeys", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "b")); err == nil {
		t.Fatal("a refused export wrote a file")
	}
}

func TestTheDefaultMaterialReaderRefusesNamingTheKeyID(t *testing.T) {
	_, err := defaultMaterial(keystore.Key{Entry: keystore.Entry{ID: "s1:export-memory"}})
	if !errors.Is(err, ErrMaterial) || !strings.Contains(err.Error(), "s1:export-memory") {
		t.Fatalf("the default reader gave %v, want ErrMaterial naming the key id", err)
	}
}

func TestExportRefusesAStoreOrDiskFailureAndWritesNothing(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	for name, store := range map[string]keystore.Store{
		"list": failing{Store: f.store, list: true}, "get": failing{Store: f.store, get: true},
	} {
		if _, err := Export(context.Background(), store, []byte("signed-by-a"), present("a"), dir, name, f.log); err == nil {
			t.Fatalf("a %s failure was not refused", name)
		}
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			t.Fatalf("a %s failure wrote a file", name)
		}
	}
	notAFolder := filepath.Join(dir, "list")
	if err := os.WriteFile(notAFolder, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{"", notAFolder, filepath.Join(notAFolder, "exports")} {
		if _, err := Export(context.Background(), f.store, []byte("signed-by-a"), present("a"), folder, "keys.json",
			f.log); err == nil {
			t.Fatalf("an export into the folder %q was accepted", folder)
		}
	}
	for _, l := range f.logs {
		if l.event != EventRefused || len(l.ids) != 0 {
			t.Fatalf("a failed export logged %+v", l)
		}
	}
}

// The export reads a key's material through the key store's export reader; a key with none is refused by key id.
func TestTheStoreMaterialReaderGivesTheStoredBytesAndRefusesAKeyWithNone(t *testing.T) {
	store := keystore.Open(keystore.Memory())
	material := bytes.Repeat([]byte{8}, 32)
	now := time.Now()
	if err := store.Add(t.Context(), keystore.Entry{
		ID: "s1:export-read", Algorithm: exportCipher, Purpose: keystore.PurposeMemorySeal, Generation: "s1:export-read",
		ValidFrom: now, AnnounceAt: &now,
	}, material); err != nil {
		t.Fatal(err)
	}
	k, err := store.Get(t.Context(), "s1:export-read")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := storeMaterial(k); err != nil || !bytes.Equal(got, material) {
		t.Fatalf("the store reader gave %v", err)
	}
	if _, err := storeMaterial(keystore.Key{Entry: keystore.Entry{ID: "s1:export-none"}}); !errors.Is(err, ErrMaterial) {
		t.Fatalf("a key with no material gave %v", err)
	}
}
