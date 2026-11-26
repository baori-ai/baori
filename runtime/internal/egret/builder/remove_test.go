package builder

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// @obligation AC-19
// TestRemoveBuildRemovesTheImageOfAReleaseOnce proves retention's RemoveBuild removes the image and the scratch of a
// release's build, keeps an image another release of the same source still uses, and removes nothing for a release
// it never built.
func TestRemoveBuildRemovesTheImageOfAReleaseOnce(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	b := fixture(t, docker, "a")
	first, err := b.Build(t.Context(), release("one"), digestOf("a"))
	if err != nil {
		t.Fatalf("building: %v", err)
	}
	if _, err := b.Build(t.Context(), release("two"), digestOf("a")); err != nil {
		t.Fatalf("building again: %v", err)
	}
	if err := b.RemoveBuild(t.Context(), release("one").Digest); err != nil {
		t.Fatalf("removing the first build: %v", err)
	}
	if _, held := docker.images[first.Image]; !held {
		t.Fatal("the image another release still uses was removed")
	}
	if err := b.RemoveBuild(t.Context(), release("two").Digest); err != nil {
		t.Fatalf("removing the second build: %v", err)
	}
	if _, held := docker.images[first.Image]; held || !docker.has("DELETE /volumes/"+buildName("a")) {
		t.Fatalf("the last release's image or scratch stayed: %v", docker.calls)
	}
	if err := b.RemoveBuild(t.Context(), release("never").Digest); err != nil {
		t.Fatalf("a release never built removed something: %v", err)
	}
}

// TestRemoveBuildReportsAnEngineFailure proves a scratch the engine refuses to remove is an error retention reports.
func TestRemoveBuildReportsAnEngineFailure(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	b := fixture(t, docker, "a")
	if _, err := b.Build(t.Context(), release("one"), digestOf("a")); err != nil {
		t.Fatalf("building: %v", err)
	}
	docker.fails = "DELETE /volumes"
	if err := b.RemoveBuild(t.Context(), release("one").Digest); err == nil {
		t.Fatal("a refused scratch removal was not reported")
	}
}

// @obligation AC-19
// TestRemoveBuildAfterARestart proves a build is recorded on the state volume under builds/<release>/, a builder
// opened again on the same state folder (a restarted connector) removes that build's image, scratch and record, keeps
// an image another recorded release still uses, and skips a record that does not read.
func TestRemoveBuildAfterARestart(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	before := fixture(t, docker, "a")
	first := buildTwice(t, before)
	writeJunkRecord(t, before.cfg.StateDir)
	after, err := Open(Options{Config: before.cfg, Docker: docker.client(), Sources: before.sources})
	if err != nil || len(after.images) != 2 {
		t.Fatalf("the restarted builder knows %v (%v), want the two recorded releases", after, err)
	}
	if err := after.RemoveBuild(t.Context(), release("one").Digest); err != nil {
		t.Fatalf("removing the first build: %v", err)
	}
	if _, held := docker.images[first.Image]; !held {
		t.Fatal("the image another recorded release still uses was removed")
	}
	if err := after.RemoveBuild(t.Context(), release("two").Digest); err != nil {
		t.Fatalf("removing the second build: %v", err)
	}
	if _, held := docker.images[first.Image]; held || !docker.has("DELETE /volumes/"+buildName("a")) {
		t.Fatalf("the image or scratch of a build before the restart stayed: %v", docker.calls)
	}
	if _, err := os.Stat(after.recordDir(release("two").Digest)); !os.IsNotExist(err) {
		t.Fatalf("the build record stayed: %v", err)
	}
}

// buildTwice builds source a for the releases one and two, which share one image, and gives the first build.
func buildTwice(t *testing.T, b *Builder) chain.BuildResult {
	t.Helper()
	first, err := b.Build(t.Context(), release("one"), digestOf("a"))
	if err != nil {
		t.Fatalf("building: %v", err)
	}
	if _, err := b.Build(t.Context(), release("two"), digestOf("a")); err != nil {
		t.Fatalf("building again: %v", err)
	}
	return first
}

// writeJunkRecord writes a build record that does not read, which a restarted builder skips.
func writeJunkRecord(t *testing.T, state string) {
	t.Helper()
	junk := filepath.Join(state, buildsFolder, strings.Repeat("e", 64))
	if err := os.MkdirAll(junk, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(junk, recordName), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestBuildRecordsFailClosed proves a state folder the builder cannot write refuses to open with a sentence naming
// the folder, and a build whose record cannot be written fails and leaves no image.
func TestBuildRecordsFailClosed(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	b := fixture(t, docker, "a")
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := b.cfg
	cfg.StateDir = blocked
	if _, err := Open(Options{Config: cfg, Docker: docker.client()}); err == nil ||
		!strings.Contains(err.Error(), blocked) {
		t.Fatalf("an unwritable state folder opened: %v", err)
	}
	b.cfg.StateDir = blocked
	result, err := b.Build(t.Context(), release("one"), digestOf("a"))
	if err == nil || len(docker.images) != 0 {
		t.Fatalf("a build with no record got %v %v, images %v", result, err, docker.images)
	}
}
