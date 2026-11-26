package builder

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// @obligation AC-19
// TestRemoveBuildRemovesTheImageOfAReleaseOnce proves retention's RemoveBuild takes one release's name off its image,
// keeps an image another release of the same source still uses, deletes the image with its last name, never asks
// the engine for force, and removes nothing for a release it never built. No scratch outlives its build.
func TestRemoveBuildRemovesTheImageOfAReleaseOnce(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	b := fixture(t, docker, "a")
	first := buildTwice(t, b)
	if len(docker.volumes) != 0 {
		t.Fatalf("a scratch outlived its build: %v", docker.volumes)
	}
	if err := b.RemoveBuild(t.Context(), release("one").Digest); err != nil {
		t.Fatalf("removing the first build: %v", err)
	}
	if !docker.held(first.Image) {
		t.Fatal("the image another release still uses was removed")
	}
	if err := b.RemoveBuild(t.Context(), release("two").Digest); err != nil {
		t.Fatalf("removing the second build: %v", err)
	}
	if docker.held(first.Image) || docker.forced {
		t.Fatalf("the last release's image stayed or was forced: %v", docker.calls)
	}
	if err := b.RemoveBuild(t.Context(), release("never").Digest); err != nil {
		t.Fatalf("a release never built removed something: %v", err)
	}
}

// TestRemoveBuildKeepsAnImageAContainerRuns proves an image a container runs is refused by the engine, the refusal is
// an error retention reports, and the record stays so the next sweep tries again.
//
// @obligation AC-27
func TestRemoveBuildKeepsAnImageAContainerRuns(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	b := fixture(t, docker, "a")
	result, err := b.Build(t.Context(), release("one"), digestOf("a"))
	if err != nil {
		t.Fatalf("building: %v", err)
	}
	docker.inUse[result.Image] = true
	if err := b.RemoveBuild(t.Context(), release("one").Digest); err == nil {
		t.Fatal("removing an image a container runs was not reported")
	}
	if _, err := os.Stat(b.recordDir(release("one").Digest)); err != nil || !docker.held(result.Image) {
		t.Fatalf("the record or image of a running release went: %v", err)
	}
}

// TestJoinedBuildRecordsEveryRelease proves two releases of one source built at once share one build, and each is
// recorded with its own name on the image, so removing one release's build leaves the other's image.
//
// @obligation AC-58
func TestJoinedBuildRecordsEveryRelease(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		docker := newStandin(RuntimeGVisor)
		hold := holding(docker)
		b := fixture(t, docker, "a")
		results := make([]chain.BuildResult, 2)
		var wg sync.WaitGroup
		for i, word := range []string{"one", "two"} {
			wg.Go(func() { results[i], _ = b.Build(t.Context(), release(word), digestOf("a")) })
			synctest.Wait()
		}
		close(hold)
		wg.Wait()
		if len(builders(docker)) != 1 || results[0].Image == "" || results[0].Image != results[1].Image ||
			results[1].ReleaseDigest != release("two").Digest {
			t.Fatalf("got %+v from builds %v, want one shared build", results, builders(docker))
		}
		if err := b.RemoveBuild(t.Context(), release("one").Digest); err != nil {
			t.Fatal(err)
		}
		if !docker.held(results[0].Image) {
			t.Fatal("the joined release's image was removed with the other release's build")
		}
		if _, err := os.Stat(filepath.Join(b.recordDir(release("two").Digest), recordName)); err != nil {
			t.Fatalf("the joined release has no build record: %v", err)
		}
	})
}

// TestRemoveBuildAfterARestart proves a build is recorded on the state volume under builds/<release>/, and a
// builder opened again on the same state folder (a restarted connector) removes that build by its release's name,
// keeps an image another recorded release still uses, and skips a record that does not read.
//
// @obligation AC-19
func TestRemoveBuildAfterARestart(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	before := fixture(t, docker, "a")
	first := buildTwice(t, before)
	writeRecord(t, before.cfg.StateDir, strings.Repeat("e", 64), []byte("not json"))
	after, err := Open(Options{Config: before.cfg, Docker: docker.client(), Sources: before.sources})
	if err != nil || len(after.images) != 2 {
		t.Fatalf("the restarted builder knows %v (%v), want the two recorded releases", after, err)
	}
	if err := after.RemoveBuild(t.Context(), release("one").Digest); err != nil || !docker.held(first.Image) {
		t.Fatalf("removing the first build: %v", err)
	}
	if err := after.RemoveBuild(t.Context(), release("two").Digest); err != nil || docker.held(first.Image) {
		t.Fatalf("the image of a build before the restart stayed: %v", err)
	}
	if _, err := os.Stat(after.recordDir(release("two").Digest)); !os.IsNotExist(err) {
		t.Fatalf("the build record stayed: %v", err)
	}
}

// TestTamperedRecordsAreSkipped proves a record naming an image that is not an image id, a scratch that is not a
// build's, or a source that is not a digest is skipped when the builder opens, and the removal of a release goes by
// the release's own name, never the image a record holds.
//
// @obligation AC-27
func TestTamperedRecordsAreSkipped(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	b := fixture(t, docker, "a")
	for hex, record := range map[string]kept{
		strings.Repeat("1", 64): {Image: "baori-runtime:latest"},
		strings.Repeat("2", 64): {Image: digestOf("x"), Volume: "connector-state"},
		strings.Repeat("3", 64): {Image: digestOf("x"), Source: "../../etc"},
	} {
		data, _ := json.Marshal(record)
		writeRecord(t, b.cfg.StateDir, hex, data)
	}
	good, _ := json.Marshal(kept{Image: digestOf("x"), Volume: "baori-build-0123456789abcdef"})
	writeRecord(t, b.cfg.StateDir, strings.Repeat("4", 64), good)
	opened, err := Open(Options{Config: b.cfg, Docker: docker.client(), Sources: b.sources})
	if err != nil || len(opened.images) != 1 {
		t.Fatalf("opened %v (%v), want the one record of a build's shape", opened.images, err)
	}
	if err := opened.RemoveBuild(t.Context(), "sha256:"+strings.Repeat("4", 64)); err != nil {
		t.Fatal(err)
	}
	if docker.has("DELETE /images/"+digestOf("x")) || !docker.has("DELETE /images/baori-release-4444") {
		t.Fatalf("the removal went by the record's image: %v", docker.calls)
	}
}

// TestRemoveBuildReportsAnEngineFailure proves an image or an old scratch the engine refuses to remove is an error
// retention reports.
func TestRemoveBuildReportsAnEngineFailure(t *testing.T) {
	for _, fails := range []string{"DELETE /images", "DELETE /volumes"} {
		docker := newStandin(RuntimeGVisor)
		b := fixture(t, docker, "a")
		b.images[release("one").Digest] = kept{Image: digestOf("x"), Volume: "baori-build-0123456789abcdef"}
		docker.fails = fails
		if err := b.RemoveBuild(t.Context(), release("one").Digest); err == nil {
			t.Fatalf("a refused %s was not reported", fails)
		}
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

// writeRecord writes a build record under the release hex.
func writeRecord(t *testing.T, state, hex string, data []byte) {
	t.Helper()
	dir := filepath.Join(state, buildsFolder, hex)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, recordName), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestBuildRecordsFailClosed proves a state folder the builder cannot write refuses to open with a sentence naming
// the folder, and a build whose record cannot be written fails and takes its name off the image again, which
// deletes an image no other release uses.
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
	if err == nil || len(docker.images) != 0 || docker.forced {
		t.Fatalf("a build with no record got %v %v, images %v", result, err, docker.images)
	}
}

// TestFailedRecordKeepsTheServingImage proves a rebuild of the serving release's source whose record cannot be
// written takes only its own name off the shared image, so the serving release's image stays.
//
// @obligation AC-27
func TestFailedRecordKeepsTheServingImage(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	b := fixture(t, docker, "a")
	serving, err := b.Build(t.Context(), release("one"), digestOf("a"))
	if err != nil {
		t.Fatal(err)
	}
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	b.cfg.StateDir = blocked
	if _, err := b.Build(t.Context(), release("two"), digestOf("a")); err == nil {
		t.Fatal("a build with no record was taken")
	}
	if !docker.held(serving.Image) || docker.forced {
		t.Fatal("a failed record removed the serving release's image")
	}
}
