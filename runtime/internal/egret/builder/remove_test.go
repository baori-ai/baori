package builder

import (
	"testing"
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
