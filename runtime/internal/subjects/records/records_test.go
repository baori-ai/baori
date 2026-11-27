package records_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/subjects/records"
)

const digest = "hmac-sha256:aaaa"

// @obligation AC-69 PI-15
// TestAC69OnlyTheRecordsNamingThePersonGo erases by digest and by run from one object, a list and JSON lines: the
// other records stay, a short id is never searched, and bytes that are not JSON are left alone.
func TestAC69OnlyTheRecordsNamingThePersonGo(t *testing.T) {
	match := records.Either(records.Holding(digest, ""), records.OnRuns("r-1"))
	cases := []struct {
		name, in, out string
		removed       int
		json          bool
	}{
		{"object", `{"a":{"b":["` + digest + `"]}}`, "", 1, true},
		{"object kept", `{"environment":"production","n":"1"}`, `{"environment":"production","n":"1"}`, 0, true},
		{"list", `[{"run":"r-1"},{"run_id":"r-2"},"x"]`, `[{"run_id":"r-2"},"x"]`, 1, true},
		{"list all", `[{"run_id":"r-1"}]`, "", 1, true},
		{"list kept", `[1,2]`, `[1,2]`, 0, true},
		{"lines", "{\"run\":\"r-1\"}\n\n{\"run\":\"r-3\"}\n", "{\"run\":\"r-3\"}\n", 1, true},
		{"lines all", "{\"run\":\"r-1\"}\n{\"w\":\"" + digest + "\"}\n", "", 2, true},
		{"not json", "production 1\n", "production 1\n", 0, false},
	}
	for _, c := range cases {
		kept, removed, isJSON := records.Erase([]byte(c.in), match)
		if string(kept) != c.out || removed != c.removed || isJSON != c.json {
			t.Fatalf("%s: kept %q removed %d json %v", c.name, kept, removed, isJSON)
		}
	}
	if records.Holding("")(map[string]any{"a": ""}) || records.OnRuns("r-1")("r-1") {
		t.Fatal("an empty digest or a bare string matched")
	}
}

func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// @obligation AC-69 PI-15
// TestAC69AFolderShowsAndErasesRecordByRecord shows the files holding the person, then erases: a file left empty goes,
// a file with another person's records is written again with them, and a sealed file goes whole.
func TestAC69AFolderShowsAndErasesRecordByRecord(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"a/one.json": `{"w":"` + digest + `"}`, "a/mixed.json": `[{"w":"` + digest + `"},{"w":"bob"}]`,
		"b/other.json": `{"w":"bob"}`,
	})
	folder := records.Folder{Dir: dir}
	found, err := folder.Show(context.Background(), records.Holding(digest))
	if err != nil || len(found) != 2 || found[0].File != "a/mixed.json" {
		t.Fatalf("show gave %+v (%v)", found, err)
	}
	if n, err := folder.Erase(context.Background(), records.Holding(digest)); n != 2 || err != nil {
		t.Fatalf("erase removed %d (%v)", n, err)
	}
	mixed, _ := os.ReadFile(filepath.Join(dir, "a", "mixed.json")) //nolint:gosec // a file the test wrote
	if _, err := os.Stat(filepath.Join(dir, "a", "one.json")); err == nil || string(mixed) != `[{"w":"bob"}]` {
		t.Fatalf("one.json stayed or mixed.json is %q", mixed)
	}
	sealedGoesWhole(t)
}

// sealedGoesWhole erases from sealed files: one naming the person goes whole, the other stays.
func sealedGoesWhole(t *testing.T) {
	t.Helper()
	sealedDir := t.TempDir()
	write(t, sealedDir, map[string]string{"m.held": "s:[{\"w\":\"" + digest + "\"},{\"w\":\"bob\"}]", "n.held": "s:{}"})
	open := func(raw []byte) ([]byte, error) { return []byte(strings.TrimPrefix(string(raw), "s:")), nil }
	sealed := records.Folder{Dir: sealedDir, Open: open}
	if n, err := sealed.Erase(context.Background(), records.Holding(digest)); n != 1 || err != nil {
		t.Fatalf("the sealed erase removed %d (%v)", n, err)
	}
	if left, _ := os.ReadDir(sealedDir); len(left) != 1 {
		t.Fatalf("%d sealed files left, want the other one", len(left))
	}
}

// @obligation AC-69 PI-15
// TestAC69AFolderThatCannotBeReadOrWrittenIsAnError: no folder and a missing one hold nothing; a folder that is a
// file, a sealed file that cannot be opened, a folder that cannot be written and a stopped erase are errors.
func TestAC69AFolderThatCannotBeReadOrWrittenIsAnError(t *testing.T) {
	ctx := context.Background()
	match := records.Holding(digest)
	for _, folder := range []records.Folder{{}, {Dir: filepath.Join(t.TempDir(), "none")}} {
		if n, err := folder.Erase(ctx, match); n != 0 || err != nil {
			t.Fatalf("%q erased %d (%v)", folder.Dir, n, err)
		}
	}
	dir := t.TempDir()
	write(t, dir, map[string]string{"locked/a.json": `[{"w":"` + digest + `"},{"w":"bob"}]`, "file": "x"})
	locked := filepath.Join(dir, "locked")
	if err := os.Chmod(locked, 0o500); err != nil { //nolint:gosec // a folder made read-only to test a failed write
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) }) //nolint:gosec // the test folder made writable again
	broken := func([]byte) ([]byte, error) { return nil, errors.New("no key") }
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	for name, run := range map[string]func() error{
		"a file": func() error {
			_, err := (records.Folder{Dir: filepath.Join(dir, "file")}).Erase(ctx, match)
			return err
		},
		"sealed":      func() error { _, err := (records.Folder{Dir: locked, Open: broken}).Erase(ctx, match); return err },
		"locked":      func() error { _, err := (records.Folder{Dir: locked}).Erase(ctx, match); return err },
		"stopped":     func() error { _, err := (records.Folder{Dir: locked}).Show(stopped, match); return err },
		"unreadable":  func() error { return unreadable(ctx, t, match) },
		"undeletable": func() error { return undeletable(ctx, t, match) },
	} {
		if run() == nil {
			t.Fatalf("%s gave no error", name)
		}
	}
}

// unreadable erases in a folder holding a file that cannot be read.
func unreadable(ctx context.Context, t *testing.T, match records.Match) error {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.json": "{}"})
	if err := os.Chmod(filepath.Join(dir, "a.json"), 0o000); err != nil {
		t.Fatal(err)
	}
	_, err := records.Folder{Dir: dir}.Erase(ctx, match)
	return err
}

// undeletable erases a whole file from a folder that cannot be written.
func undeletable(ctx context.Context, t *testing.T, match records.Match) error {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, map[string]string{"in/a.json": `{"w":"` + digest + `"}`})
	in := filepath.Join(dir, "in")
	if err := os.Chmod(in, 0o500); err != nil { //nolint:gosec // a folder made read-only to test a failed write
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(in, 0o700) }) //nolint:gosec // the test folder made writable again
	_, err := records.Folder{Dir: in}.Erase(ctx, match)
	return err
}
