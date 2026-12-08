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
	"slices"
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

func cryptojobIDs(ids []cryptojob.KeyID) []byte {
	var b bytes.Buffer
	for _, id := range ids {
		b.WriteString(string(id))
	}
	return b.Bytes()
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

// exportCipher is the cipher of the memory key the store reader test keeps.
const exportCipher = "aes-256-gcm"

// @obligation AC-60
// The export goes only into its one folder: a name that is not a plain file name is refused before presence is asked,
// and nothing is written anywhere.
func TestExportRefusesANameThatIsNotAPlainFileNameAndWritesNothing(t *testing.T) {
	f := newFixture(t)
	parent := t.TempDir()
	dir := filepath.Join(parent, "exports")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(parent, "escaped.json")
	for _, name := range []string{
		"../escaped.json", outside, "sub/keys.json", `sub\keys.json`, "", strings.Repeat("a", 129), "..", ".", "keys.",
		".hidden", "-keys.json", "keys json",
	} {
		asked := false
		verify := func(b []byte) (string, error) { asked = true; return present("a")(b) }
		_, err := Export(context.Background(), f.store, []byte("signed-by-a"), verify, dir, name, f.log)
		if !errors.Is(err, ErrName) || asked {
			t.Fatalf("the name %q gave %v (presence asked %v), want ErrName before presence", name, err, asked)
		}
		if !strings.Contains(err.Error(), "such as keys-2026-12-08.json") {
			t.Fatalf("the refusal %q does not show the expected shape", err)
		}
	}
	if _, err := os.Stat(outside); err == nil {
		t.Fatal("a refused name wrote outside the exports folder")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("a refused name wrote %d files in the exports folder", len(entries))
	}
	if err := CheckName(strings.Repeat("a", 128)); err != nil {
		t.Fatalf("a 128-character name was refused: %v", err)
	}
	if len(f.logs) != 0 {
		t.Fatalf("a refused name logged %+v", f.logs)
	}
}

// @obligation AC-60
// A symlink inside the exports folder that points outside it is never followed: the export refuses and nothing is
// written outside, even when the create is reached directly.
func TestExportDoesNotFollowASymlinkOutOfTheExportsFolder(t *testing.T) {
	f := newFixture(t)
	parent := t.TempDir()
	dir := filepath.Join(parent, "exports")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(parent, "outside.json")
	if err := os.Symlink(outside, filepath.Join(dir, "keys.json")); err != nil {
		t.Fatal(err)
	}
	_, err := Export(context.Background(), f.store, []byte("signed-by-a"), present("a"), dir, "keys.json", f.log)
	if !errors.Is(err, ErrExists) {
		t.Fatalf("a symlink in the exports folder gave %v, want ErrExists", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if err := write(root, "keys.json", File{}); err == nil {
		t.Fatal("the create followed a symlink out of the exports folder")
	}
	if err := os.Symlink(parent, filepath.Join(dir, "up")); err != nil {
		t.Fatal(err)
	}
	if err := write(root, "up/outside.json", File{}); err == nil {
		t.Fatal("the create followed a folder symlink out of the exports folder")
	}
	if _, err := os.Lstat(outside); err == nil {
		t.Fatal("the export wrote outside the exports folder")
	}
}

// An exports folder path that is a file, or lies under one, refuses the export for any user before presence is asked.
func TestExportRefusesAFolderPathThatIsNotAFolder(t *testing.T) {
	f := newFixture(t)
	file := filepath.Join(t.TempDir(), "not-a-folder")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{file, filepath.Join(file, "exports")} {
		if _, err := Export(context.Background(), f.store, []byte("signed-by-a"), present("a"), dir, "keys.json",
			f.log); err == nil {
			t.Fatalf("an export into %s was accepted", dir)
		}
	}
	if len(f.logs) != 0 {
		t.Fatalf("the log is %+v, want nothing before presence is asked", f.logs)
	}
}

// A folder the guard cannot open or write refuses the export, logs the attempt and leaves nothing behind. Root reads
// and writes every folder, so for root the same folders take the export, as an owner-only file: every user checks
// what its modes give.
func TestExportRefusesAFolderItCannotOpenOrWrite(t *testing.T) {
	root := os.Geteuid() == 0
	f := newFixture(t)
	parent := t.TempDir()
	for _, c := range []struct {
		mode os.FileMode
		name string
	}{{0o000, "closed"}, {0o500, "read-only"}} {
		dir := filepath.Join(parent, c.name)
		if err := os.Mkdir(dir, c.mode); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o700) }) //nolint:gosec // the test's own temp folder
		path, err := Export(context.Background(), f.store, []byte("signed-by-a"), present("a"), dir, "keys.json",
			f.log)
		folderModeGave(t, root, c.name, path, err)
	}
	want := []string{EventRefused}
	if root {
		want = []string{EventExported, EventExported}
	}
	got := make([]string, 0, len(f.logs))
	for _, entry := range f.logs {
		got = append(got, entry.event)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("the log is %+v, want %v", f.logs, want)
	}
}

// folderModeGave checks one export into a folder of a closed mode: refused for an ordinary user, an owner-only file
// for root.
func folderModeGave(t *testing.T, root bool, name, path string, err error) {
	t.Helper()
	if !root {
		if err == nil {
			t.Fatalf("an export into a %s folder was accepted", name)
		}
		return
	}
	if err != nil {
		t.Fatalf("root's export into a %s folder was refused: %v", name, err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("root's export into a %s folder wrote %q (%v), want an owner-only file", name, path, err)
	}
}
