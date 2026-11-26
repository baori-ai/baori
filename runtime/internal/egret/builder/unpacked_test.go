package builder

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// treeTar is an engine archive of /build/src: every name under src/, with a folder, a link and the build's own parts.
func treeTar(files map[string]string) []byte {
	var out bytes.Buffer
	tw := tar.NewWriter(&out)
	_ = tw.WriteHeader(&tar.Header{Name: "src/", Typeflag: tar.TypeDir, Mode: 0o755})
	_ = tw.WriteHeader(&tar.Header{Name: "src/link", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"})
	for name, body := range files {
		_ = tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(body))})
		_, _ = io.WriteString(tw, body)
	}
	_ = tw.Close()
	return out.Bytes()
}

// unpackedBox is the sandbox the unpacked-source tests read the tree from.
const unpackedBox = "box"

// @obligation UE-27
// TestUE27ABuildKeepsItsUnpackedSourceAsAPlainTar proves a build writes the plain tar of the source tree the sandbox
// unpacked into its build record, named from the source root, with the build's output, node_modules, .git and links
// left out, and Open finds it by the source digest it was built from.
func TestUE27ABuildKeepsItsUnpackedSourceAsAPlainTar(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	b := fixture(t, docker, "a")
	docker.boxes[unpackedBox] = &box{name: unpackedBox, killed: make(chan struct{})}
	docker.rawArchive = treeTar(map[string]string{
		"src/app/agent.ts": "export const a = 1\n", "src/node_modules/x/index.js": "x", "src/.git/HEAD": "ref",
		"src/.baori/entries.json": "{}",
	})
	b.keepUnpacked(t.Context(), &sandboxRun{builder: unpackedBox}, release("a").Digest)
	b.images[release("a").Digest] = kept{Image: "sha256:" + strings.Repeat("c", 64), Source: digestOf("a")}
	file, err := b.Open(digestOf("a"))
	if err != nil {
		t.Fatalf("the unpacked source was not kept: %v", err)
	}
	defer func() { _ = file.Close() }()
	raw, _ := io.ReadAll(file)
	if names := tarNames(raw); !slices.Equal(names, []string{"app/agent.ts"}) {
		t.Fatalf("got %v, want the source alone, named from its root", names)
	}
	if _, err := b.Open(digestOf("never built")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a source never built gave %v", err)
	}
}

// @obligation UE-27
// TestUE27AnUnpackedSourceThatCannotBeKeptLeavesNone proves an engine that does not answer, a broken tree, a tree too
// big and a record folder that cannot be written each leave no source.tar.
func TestUE27AnUnpackedSourceThatCannotBeKeptLeavesNone(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	docker.fails = "GET /containers/box/archive"
	b := fixture(t, docker, "a")
	b.keepUnpacked(t.Context(), &sandboxRun{builder: unpackedBox}, release("a").Digest)
	if _, err := os.Stat(filepath.Join(b.recordDir(release("a").Digest), unpackedName)); err == nil {
		t.Fatal("an engine that did not answer left a source")
	}
	if err := b.writeUnpacked(release("a").Digest, strings.NewReader("not a tar")); err == nil {
		t.Fatal("a broken tree was kept")
	}
	var big bytes.Buffer
	tw := tar.NewWriter(&big)
	for i := range maxUnpackedN + 1 {
		_ = tw.WriteHeader(&tar.Header{
			Name:     "src/f" + strings.Repeat("x", i%7) + string(rune('a'+i%26)),
			Typeflag: tar.TypeReg, Size: 0,
		})
	}
	_ = tw.Close()
	if err := b.writeUnpacked(release("a").Digest, &big); !errors.Is(err, errUnpackedTooBig) {
		t.Fatalf("a tree too big gave %v", err)
	}
	blocked := fixture(t, newStandin(RuntimeGVisor), "a")
	_ = os.WriteFile(filepath.Join(blocked.cfg.StateDir, "blocked"), nil, 0o600)
	blocked.cfg.StateDir = filepath.Join(blocked.cfg.StateDir, "blocked")
	if err := blocked.writeUnpacked(release("a").Digest, bytes.NewReader(treeTar(nil))); err == nil {
		t.Fatal("a record folder that cannot be made was written")
	}
}
