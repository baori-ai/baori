package sources

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

func codeIs(err error, code string) bool {
	var refusal egret.Refusal
	return errors.As(err, &refusal) && refusal.Code == code
}

func readBack(t *testing.T, store *Store, digest string) []byte {
	t.Helper()
	reader, err := store.Open(digest)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	got, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestStoreKeepsOpensAndLists proves a stored archive is read back whole and listed with its size and time, and a
// second Put of the same digest reads nothing.
func TestStoreKeepsOpensAndLists(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	digest := archiveDigest()
	if err := store.Put(context.Background(), digest, []byte("bundle"), strings.NewReader(archiveBody)); err != nil {
		t.Fatal(err)
	}
	if err := store.Put(context.Background(), digest, []byte("bundle"), tripwire{t}); err != nil {
		t.Fatalf("got %v on the same digest again, want a no-op", err)
	}
	got := readBack(t, store, digest)
	list, err := store.List()
	want := chain.SourceEntry{Digest: digest, SizeBytes: int64(len(archiveBody))}
	if string(got) != archiveBody || err != nil || len(list) != 1 {
		t.Fatalf("got %q and %+v, %v; want the archive listed", got, list, err)
	}
	if list[0].Digest != want.Digest || list[0].SizeBytes != want.SizeBytes || time.Since(list[0].StoredAt) > time.Minute {
		t.Errorf("got %+v, want %+v stored within the last minute", list[0], want)
	}
}

// TestStoreRemovesTheArchiveAndItsBundle proves Remove deletes both files and a digest not stored is not an error.
func TestStoreRemovesTheArchiveAndItsBundle(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Put(context.Background(), archiveDigest(), []byte("b"), strings.NewReader(archiveBody)); err != nil {
		t.Fatal(err)
	}
	if err := store.Remove(archiveDigest()); err != nil || store.Has(archiveDigest()) {
		t.Fatalf("got %v and has %v after Remove, want removed", err, store.Has(archiveDigest()))
	}
	if err := store.Remove(archiveDigest()); err != nil {
		t.Errorf("got %v removing a digest not stored, want nil", err)
	}
	if files := dirEntries(t, filepath.Dir(store.archive("x"))); len(files) != 0 {
		t.Errorf("got files %v, want none", files)
	}
}

// TestStoreRefusesADigestThatIsNotSha256Hex proves a key that is not sha256 and 64 lowercase hex digits reaches no
// file: Has is false and Open, Put and Remove refuse it.
func TestStoreRefusesADigestThatIsNotSha256Hex(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	other := "sha512:" + strings.Repeat("a", 64)
	for _, bad := range []string{"", "sha256:../x", strings.ToUpper(archiveDigest()), other} {
		_, openErr := store.Open(bad)
		putErr := store.Put(context.Background(), bad, nil, strings.NewReader(""))
		if store.Has(bad) || !codeIs(openErr, "digest-mismatch") || !codeIs(putErr, "digest-mismatch") ||
			!codeIs(store.Remove(bad), "digest-mismatch") {
			t.Errorf("%q: got a digest the store accepted, want it refused", bad)
		}
	}
}

// TestNewStoreClearsStoppedUploadsAndNamesAFolderItCannotWrite proves a start removes temp files a stopped upload
// left, and a folder that cannot be made is an error naming it.
func TestNewStoreClearsStoppedUploadsAndNamesAFolderItCannotWrite(t *testing.T) {
	dir := t.TempDir()
	temp := filepath.Join(dir, "sources", ".tmp")
	if err := os.MkdirAll(temp, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(temp, "upload-1"), []byte("half"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewStore(dir); err != nil || len(dirEntries(t, dir)) != 0 {
		t.Fatalf("got %v and files %v, want a clean start", err, dirEntries(t, dir))
	}
	file := filepath.Join(dir, "afile")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := NewStore(file)
	if err == nil || !strings.Contains(err.Error(), filepath.Join(file, "sources")) ||
		!strings.Contains(err.Error(), "BAORI_CONNECTOR_DIR") {
		t.Errorf("got %v, want a sentence naming the folder and the fix", err)
	}
}

// TestStoreWriteFailuresLeaveNothing proves a store whose folder went away, and a read of a folder that is gone,
// answer errors rather than half a file.
func TestStoreWriteFailuresLeaveNothing(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(dir, "sources")); err != nil {
		t.Fatal(err)
	}
	if err := store.Put(context.Background(), archiveDigest(), nil, strings.NewReader(archiveBody)); err == nil {
		t.Error("got no error writing into a missing folder, want one")
	}
	if _, err := store.List(); err == nil {
		t.Error("got no error listing a missing folder, want one")
	}
	if err := store.clearTemp(); err == nil {
		t.Error("got no error clearing a missing temp folder, want one")
	}
}

// TestStoreKeepFailureRemovesTheBundle proves that when the archive cannot be put in place the bundle written first
// is removed again, so an archive and its bundle are always found together.
func TestStoreKeepFailureRemovesTheBundle(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	hexName := strings.TrimPrefix(archiveDigest(), "sha256:")
	blocker := filepath.Join(dir, "sources", hexName+archiveSuffix)
	if err := os.MkdirAll(filepath.Join(blocker, "inner"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := store.Put(context.Background(), archiveDigest(), []byte("b"), strings.NewReader(archiveBody)); err == nil {
		t.Fatal("got no error with a folder in the archive's place, want one")
	}
	if _, err := os.Stat(store.bundle(hexName)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("got %v, want the bundle removed", err)
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "sources", ".tmp")); len(entries) != 0 {
		t.Errorf("got %d temp files left, want none", len(entries))
	}
}

// TestListSkipsFoldersAndOtherFiles proves List names archives only.
func TestListSkipsFoldersAndOtherFiles(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sources", "note.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sources", "x"+archiveSuffix), 0o700); err != nil {
		t.Fatal(err)
	}
	if list, err := store.List(); err != nil || len(list) != 0 {
		t.Errorf("got %+v, %v, want no archives", list, err)
	}
}

// TestRemoveReportsAFailure proves a removal that fails is an error naming the source.
func TestRemoveReportsAFailure(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	hexName := strings.TrimPrefix(archiveDigest(), "sha256:")
	for _, path := range []string{store.archive(hexName), store.bundle(hexName)} {
		if err := os.MkdirAll(filepath.Join(path, "inner"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := store.Remove(archiveDigest()); err == nil || !strings.Contains(err.Error(), archiveDigest()) {
			t.Errorf("got %v, want an error naming the digest", err)
		}
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
	}
}

// TestBodyErrorSaysWhatHappened proves a cut upload's error names the cause and unwraps to it.
func TestBodyErrorSaysWhatHappened(t *testing.T) {
	err := &BodyError{Err: io.ErrUnexpectedEOF}
	if !errors.Is(err, io.ErrUnexpectedEOF) || !strings.Contains(err.Error(), "stopped before the end") {
		t.Errorf("got %v, want the cause named", err)
	}
}
