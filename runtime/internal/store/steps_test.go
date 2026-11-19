package store_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
)

func TestEachStepResultCarriesThePathItIsKeptUnder(t *testing.T) {
	found := store.WithPaths(map[string]store.StepResult{"a": {Status: "kept"}, "b/c": {Path: "stale"}})
	paths := map[string]string{}
	for _, res := range found {
		paths[res.Path] = res.Status
	}
	if len(found) != 2 || paths["a"] != "kept" || paths["b/c"] != "" {
		t.Fatalf("the results carry the wrong paths: %+v", found)
	}
	if len(store.WithPaths(nil)) != 0 {
		t.Fatal("no saved result gave a result")
	}
}
