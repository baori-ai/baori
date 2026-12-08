package export

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
)

type logged struct {
	event, who string
	ids        []cryptojob.KeyID
}

type fixture struct {
	store    keystore.Store
	material map[cryptojob.KeyID][]byte
	logs     []logged
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{store: keystore.Open(keystore.Memory()), material: map[cryptojob.KeyID][]byte{}}
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for i, e := range []keystore.Entry{
		{ID: "s1:export-memory", Algorithm: "aes-256-gcm", Purpose: keystore.PurposeMemorySeal, Generation: "g1"},
		{ID: "s1:export-link", Algorithm: "aes-256-gcm", Purpose: keystore.PurposeLinkSeal, Generation: "g1"},
	} {
		e.ValidFrom, e.AnnounceAt = at, &at
		m := bytes.Repeat([]byte{byte(0xA0 + i)}, 32)
		if err := f.store.Add(context.Background(), e, m); err != nil {
			t.Fatal(err)
		}
		f.material[e.ID] = m
	}
	old := materialOf
	materialOf = func(k keystore.Key) ([]byte, error) {
		if !keystore.Holds(k, f.material[k.ID]) {
			return nil, errors.New("not held")
		}
		return f.material[k.ID], nil
	}
	t.Cleanup(func() { materialOf = old })
	return f
}

func (f *fixture) log(event, who string, ids []cryptojob.KeyID) {
	f.logs = append(f.logs, logged{event, who, append([]cryptojob.KeyID(nil), ids...)})
}

func (f *fixture) noMaterialIn(t *testing.T, text string) {
	t.Helper()
	for _, m := range f.material {
		for _, form := range []string{string(m), hex.EncodeToString(m), base64.StdEncoding.EncodeToString(m)} {
			if strings.Contains(text, form) {
				t.Fatalf("key material appears in %q", text)
			}
		}
	}
}

func present(who string) func([]byte) (string, error) {
	return func(statement []byte) (string, error) {
		if string(statement) != "signed-by-"+who {
			return "", errors.New("the statement is not signed")
		}
		return who, nil
	}
}

//nolint:gocyclo // one scenario, read top to bottom
func TestExportWritesTheKeysOwnerOnlyAfterPresenceAndLogsIDsOnly(t *testing.T) {
	f := newFixture(t)
	path := filepath.Join(t.TempDir(), "keys.json")
	err := Export(context.Background(), f.store, []byte("signed-by-ops@example"), present("ops@example"), path, f.log)
	if err != nil {
		t.Fatal(err)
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

func cryptojobIDs(ids []cryptojob.KeyID) []byte {
	var b bytes.Buffer
	for _, id := range ids {
		b.WriteString(string(id))
	}
	return b.Bytes()
}

func TestExportRefusesAFailedPresenceCheckAndLogsTheAttempt(t *testing.T) {
	f := newFixture(t)
	path := filepath.Join(t.TempDir(), "keys.json")
	for _, verify := range []func([]byte) (string, error){present("ops@example"), nil} {
		err := Export(context.Background(), f.store, []byte("forged"), verify, path, f.log)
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
	path := filepath.Join(t.TempDir(), "keys.json")
	if err := os.WriteFile(path, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	asked := false
	verify := func(b []byte) (string, error) { asked = true; return present("ops@example")(b) }
	err := Export(context.Background(), f.store, []byte("signed-by-ops@example"), verify, path, f.log)
	if !errors.Is(err, ErrExists) || asked {
		t.Fatalf("an existing path gave %v (presence asked %v), want ErrExists before presence", err, asked)
	}
	if body, _ := os.ReadFile(path); string(body) != "mine" { //nolint:gosec // the test's own temp file
		t.Fatal("the existing file was changed")
	}
	if err := write(path, File{}); !errors.Is(err, ErrExists) {
		t.Fatalf("an exclusive create over an existing file gave %v, want ErrExists", err)
	}
	if err := Export(context.Background(), f.store, nil, verify, "", f.log); err == nil {
		t.Fatal("an empty path was accepted")
	}
}

func TestExportRefusesWithoutMaterialOrKeysAndNamesKeyIDsOnly(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	materialOf = func(k keystore.Key) ([]byte, error) {
		return nil, errors.Join(ErrMaterial, errors.New("key "+string(k.ID)))
	}
	err := Export(context.Background(), f.store, []byte("signed-by-a"), present("a"), filepath.Join(dir, "a"), nil)
	if !errors.Is(err, ErrMaterial) {
		t.Fatalf("no material reader gave %v, want ErrMaterial", err)
	}
	f.noMaterialIn(t, err.Error())
	empty := keystore.Open(keystore.Memory())
	err = Export(context.Background(), empty, []byte("signed-by-a"), present("a"), filepath.Join(dir, "b"), f.log)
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

type failing struct {
	keystore.Store
	list, get bool
}

func (f failing) List(ctx context.Context, p keystore.Purpose) ([]keystore.Entry, error) {
	if f.list {
		return nil, errors.New("list failed")
	}
	return f.Store.List(ctx, p)
}

func (f failing) Get(ctx context.Context, id cryptojob.KeyID) (keystore.Key, error) {
	if f.get {
		return keystore.Key{}, errors.New("get failed")
	}
	return f.Store.Get(ctx, id)
}

func TestExportRefusesAStoreOrDiskFailureAndWritesNothing(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	for name, store := range map[string]keystore.Store{
		"list": failing{Store: f.store, list: true}, "get": failing{Store: f.store, get: true},
	} {
		path := filepath.Join(dir, name)
		if err := Export(context.Background(), store, []byte("signed-by-a"), present("a"), path, f.log); err == nil {
			t.Fatalf("a %s failure was not refused", name)
		}
		if _, err := os.Stat(path); err == nil {
			t.Fatalf("a %s failure wrote a file", name)
		}
	}
	missing := filepath.Join(dir, "no-such-folder", "keys.json")
	if err := Export(context.Background(), f.store, []byte("signed-by-a"), present("a"), missing, f.log); err == nil {
		t.Fatal("an export into a missing folder was accepted")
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

// exportCipher is the cipher of the memory key the store reader test keeps.
const exportCipher = "aes-256-gcm"
