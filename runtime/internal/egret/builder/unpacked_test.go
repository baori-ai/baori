package builder

import (
	"archive/tar"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// treeTar is an engine archive of /build/src with one source file.
func treeTar() []byte {
	var out bytes.Buffer
	tw := tar.NewWriter(&out)
	body := "export const a = 1\n"
	_ = tw.WriteHeader(&tar.Header{Name: "src/app/agent.ts", Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(body))})
	_, _ = io.WriteString(tw, body)
	_ = tw.Close()
	return out.Bytes()
}

// unpackedBox is the sandbox the unpacked-source tests read the tree from.
const unpackedBox = "box"

// oldUnpacked writes the plain source.tar an older build left in the record of a release, and gives its path.
func oldUnpacked(t *testing.T, b *Builder, name string) string {
	t.Helper()
	dir := b.recordDir(release(name).Digest)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, unpackedName)
	if err := os.WriteFile(file, treeTar(), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// @obligation EF-08
// @obligation AC-10
// TestEF08ABuildKeepsNoPlainSourceAndAnUpgradeDropsTheOldOnes proves a build whose engine hands back its tree keeps
// no source.tar, the first build after an upgrade deletes the ones older builds left, and DropUnpacked at start
// deletes every one and leaves the rest of the record.
func TestEF08ABuildKeepsNoPlainSourceAndAnUpgradeDropsTheOldOnes(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	b := fixture(t, docker, "a")
	docker.boxes[unpackedBox] = &box{name: unpackedBox, killed: make(chan struct{})}
	docker.rawArchive = treeTar()
	old := oldUnpacked(t, b, "b")
	b.keepUnpacked(t.Context(), &sandboxRun{builder: unpackedBox}, release("a").Digest)
	for _, name := range []string{filepath.Join(b.recordDir(release("a").Digest), unpackedName), old} {
		if _, err := os.Stat(name); err == nil {
			t.Fatalf("got %s kept, want no plain source for a diff", name)
		}
	}
	first, second := oldUnpacked(t, b, "a"), oldUnpacked(t, b, "b")
	record := filepath.Join(filepath.Dir(first), "record.json")
	if err := os.WriteFile(record, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := b.DropUnpacked(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{first, second} {
		if _, err := os.Stat(name); err == nil {
			t.Fatalf("got %s after the upgrade sweep, want it deleted", name)
		}
	}
	if _, err := os.Stat(record); err != nil {
		t.Fatalf("got the rest of the build record deleted: %v", err)
	}
	if err := fixture(t, newStandin(RuntimeGVisor), "a").DropUnpacked(); err != nil {
		t.Fatalf("got %v on a server with no build records, want none", err)
	}
}
