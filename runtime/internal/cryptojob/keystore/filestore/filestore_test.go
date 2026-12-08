package filestore_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore/filestore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore/keystoretest"
)

var _ keystore.Backend = (*filestore.Folder)(nil)

func folder(t *testing.T) *filestore.Folder {
	t.Helper()
	f, err := filestore.New(filepath.Join(t.TempDir(), "keys"))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// @obligation AC-32
func TestAC32TheFolderBackendPassesTheConformanceSuite(t *testing.T) {
	keystoretest.Run(t, func(t *testing.T) keystore.Backend {
		t.Helper()
		return folder(t)
	})
}

// @obligation AC-29
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC29AKeyFileIsWrittenOnceWithMode0600AndOnlyAppended(t *testing.T) {
	ctx := context.Background()
	f := folder(t)
	if err := f.Create(ctx, "s1:file", []byte("record")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(f.Dir(), "s1:file.key")
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("AC-29 the key file is %v, %v", info.Mode(), err)
	}
	before, _ := os.ReadFile(path) //nolint:gosec // the test folder
	if err := f.Create(ctx, "s1:file", []byte("other")); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("AC-29 a second create: %v", err)
	}
	if err := f.Append(ctx, "s1:file", []byte(`{"kind":"retire"}`)); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path) //nolint:gosec // the test folder
	if !bytes.HasPrefix(after, before) || len(after) <= len(before) {
		t.Fatal("AC-29 the key file was rewritten instead of appended to")
	}
	for _, id := range []cryptojob.KeyID{"", "../escape", "a/b", ".hidden"} {
		if err := f.Create(ctx, id, []byte("x")); !errors.Is(err, filestore.ErrFolder) {
			t.Fatalf("AC-29 the id %q: %v", id, err)
		}
		if err := f.Append(ctx, id, []byte("x")); !errors.Is(err, filestore.ErrFolder) {
			t.Fatalf("AC-29 append to the id %q: %v", id, err)
		}
		if _, _, err := f.Read(ctx, id); !errors.Is(err, filestore.ErrFolder) {
			t.Fatalf("AC-29 read of the id %q: %v", id, err)
		}
	}
}

// @obligation AC-32
//
//nolint:gocognit,gocyclo,funlen // one scenario, read top to bottom
func TestAC32ATornWriteIsSkippedAndATornRecordStopsTheRead(t *testing.T) {
	ctx := context.Background()
	f := folder(t)
	if err := f.Create(ctx, "s1:torn", []byte("record")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(f.Dir(), "s1:torn.key")
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o600) //nolint:gosec // the test folder
	if err != nil {
		t.Fatal(err)
	}
	_, _ = file.WriteString("17:eyJr")
	_ = file.Close()
	if err := f.Append(ctx, "s1:torn", []byte("marker")); err != nil {
		t.Fatal(err)
	}
	record, markers, err := f.Read(ctx, "s1:torn")
	if err != nil || string(record) != "record" || len(markers) != 1 || string(markers[0]) != "marker" {
		t.Fatalf("AC-32 after a torn write: %q %q %v", record, markers, err)
	}
	if err := os.WriteFile(filepath.Join(f.Dir(), "s1:half.key"), []byte("9:cmVj"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.Read(ctx, "s1:half"); !errors.Is(err, filestore.ErrFolder) {
		t.Fatalf("AC-32 a torn record: %v", err)
	}
	if err := os.WriteFile(filepath.Join(f.Dir(), "s1:bad.key"), []byte("x:y\n4:cmVj\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.Read(ctx, "s1:bad"); !errors.Is(err, filestore.ErrFolder) {
		t.Fatalf("AC-32 a damaged record: %v", err)
	}
	if err := os.WriteFile(filepath.Join(f.Dir(), "s1:len.key"), []byte("9:cmVj\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.Read(ctx, "s1:len"); !errors.Is(err, filestore.ErrFolder) {
		t.Fatalf("AC-32 a record of the wrong length: %v", err)
	}
	if err := os.WriteFile(filepath.Join(f.Dir(), "s1:mark.key"), []byte("3:cmVj\nx\n2:!!\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if record, markers, err := f.Read(ctx, "s1:mark"); err != nil || string(record) != "rec" || len(markers) != 0 {
		t.Fatalf("AC-32 damaged markers: %q %q %v", record, markers, err)
	}
	_ = os.WriteFile(filepath.Join(f.Dir(), "notes.txt"), []byte("x"), 0o600)
	_ = os.Mkdir(filepath.Join(f.Dir(), "dir.key"), 0o700)
	ids, err := f.IDs(ctx)
	if err != nil || strings.Contains(strings.Join(idsText(ids), ","), "notes") ||
		strings.Contains(strings.Join(idsText(ids), ","), "dir") {
		t.Fatalf("AC-32 the ids are %v, %v", ids, err)
	}
}

func idsText(ids []cryptojob.KeyID) []string {
	out := []string{}
	for _, id := range ids {
		out = append(out, string(id))
	}
	return out
}

// @obligation AC-33
//
//nolint:gocognit,nestif,gocyclo,funlen // one scenario, read top to bottom
func TestAC33StartUpRefusesAnUnwritableFolderOrAMissingKey(t *testing.T) {
	ctx := context.Background()
	f := folder(t)
	if err := f.Create(ctx, "s1:held", []byte("record")); err != nil {
		t.Fatal(err)
	}
	if err := f.Check([]cryptojob.KeyID{"s1:held"}); err != nil {
		t.Fatalf("AC-33 a sound folder: %v", err)
	}
	err := f.Check([]cryptojob.KeyID{"s1:held", "s1:lost", "../bad"})
	if !errors.Is(err, filestore.ErrFolder) || !strings.Contains(err.Error(), "s1:lost, ../bad") ||
		strings.Count(err.Error(), ". ") > 0 {
		t.Fatalf("AC-33 a missing key: %v", err)
	}
	entries, _ := os.ReadDir(f.Dir())
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".write-check") {
			t.Fatal("AC-33 the write check left its probe")
		}
	}
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		if err := os.Chmod(f.Dir(), 0o500); err != nil { //nolint:gosec // read-only on purpose
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(f.Dir(), 0o700) }) //nolint:gosec // the folder mode
		if err := f.Check(nil); !errors.Is(err, filestore.ErrFolder) || !strings.Contains(err.Error(), "not writable") {
			t.Fatalf("AC-33 an unwritable folder: %v", err)
		}
		if _, err := f.IDs(ctx); err != nil {
			t.Fatalf("AC-33 a read-only folder still lists: %v", err)
		}
	}
	if _, err := filestore.New(""); !errors.Is(err, filestore.ErrFolder) {
		t.Fatalf("AC-33 no folder: %v", err)
	}
	blocker := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(blocker, []byte("x"), 0o600)
	if _, err := filestore.New(filepath.Join(blocker, "keys")); !errors.Is(err, filestore.ErrFolder) {
		t.Fatalf("AC-33 a folder under a file: %v", err)
	}
	gone, err := filestore.New(filepath.Join(t.TempDir(), "gone"))
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(gone.Dir())
	if _, err := gone.IDs(ctx); !errors.Is(err, filestore.ErrFolder) {
		t.Fatalf("AC-33 a vanished folder lists: %v", err)
	}
	if err := gone.Create(ctx, "s1:x", []byte("x")); !errors.Is(err, filestore.ErrFolder) {
		t.Fatalf("AC-33 a vanished folder creates: %v", err)
	}
}

// @obligation AC-33
func TestAC33DoctorSeesAFolderOnTheContainerLayer(t *testing.T) {
	table := strings.Join([]string{
		`22 1 0:20 / / rw,relatime - overlay overlay rw,lowerdir=/l`,
		`30 22 8:1 /volumes/keys /var/lib/baori/keys rw,relatime - ext4 /dev/sda1 rw`,
		`31 22 8:1 /x /var/lib/with\040space rw - xfs /dev/sda2 rw`,
		`short line`,
	}, "\n")
	for dir, want := range map[string]bool{
		"/var/lib/baori/keys":       false,
		"/var/lib/baori/keys/inner": false,
		"/var/lib/baori/keysextra":  true,
		"/var/lib/with space/keys":  false,
		"/tmp/keys":                 true,
	} {
		if got := filestore.ContainerLayer(dir, strings.NewReader(table)); got != want {
			t.Fatalf("AC-33 %s on the container layer is %v, want %v", dir, got, want)
		}
	}
	if filestore.ContainerLayer("/data", strings.NewReader("1 0 0:1 / / rw - ext4 /dev/root rw")) {
		t.Fatal("AC-33 a plain root file system is taken as a container layer")
	}
	f := folder(t)
	_, err := os.Stat("/proc/self/mountinfo")
	if got := f.Persistent(); err != nil && !got {
		t.Fatal("AC-33 a host with no mount table is not persistent")
	}
}

// The memory backend's run lives here, since the keystore package's own tests cannot import keystoretest.
//
// @obligation AC-32
func TestAC32TheMemoryBackendPassesTheConformanceSuite(t *testing.T) {
	keystoretest.Run(t, func(*testing.T) keystore.Backend { return keystore.Memory() })
}

// @obligation AC-32
func TestAC32AnUnreadableKeyFileIsAFolderError(t *testing.T) {
	ctx := context.Background()
	f := folder(t)
	if err := os.Mkdir(filepath.Join(f.Dir(), "s1:dir.key"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.Read(ctx, "s1:dir"); !errors.Is(err, filestore.ErrFolder) {
		t.Fatalf("AC-32 reading a folder as a key: %v", err)
	}
	if err := f.Append(ctx, "s1:dir", []byte("m")); !errors.Is(err, filestore.ErrFolder) {
		t.Fatalf("AC-32 appending to a folder as a key: %v", err)
	}
	if err := f.Create(ctx, "s1:ro", []byte("r")); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() != 0 {
		_ = os.Chmod(filepath.Join(f.Dir(), "s1:ro.key"), 0o400)
		if err := f.Append(ctx, "s1:ro", []byte("m")); !errors.Is(err, filestore.ErrFolder) {
			t.Fatalf("AC-32 appending to a read-only key file: %v", err)
		}
	}
	if !filestore.ContainerLayer(t.TempDir(), strings.NewReader("1 0 0:1 / / rw - overlay overlay rw")) {
		t.Fatal("AC-33 an existing folder on an overlay root is not seen")
	}
}
