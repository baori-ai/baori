package export

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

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
