package conformance

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

// kept is a harness whose store outlives a restart, a crash and a second guard, since each gives the same store back.
func kept(fresh func(*testing.T) store.Store) Harness {
	same := func(_ *testing.T, s store.Store) store.Store { return s }
	return Harness{Fresh: fresh, Reopen: same, Crash: same, Second: same}
}

func TestAC36TheStoreSuitePassesOnAStoreThatKeepsItsRecordsInMemory(t *testing.T) {
	Store(t, kept(func(*testing.T) store.Store { return memory.New() }))
}

func TestAC36AStoreThatBreaksAnyCallIsNamedByTheStoreSuite(t *testing.T) {
	for _, call := range calls() {
		named := 0
		for from := 1; from <= 3; from++ {
			for _, fails := range []bool{true, false} {
				h := kept(func(*testing.T) store.Store {
					return &broken{Store: memory.New(), call: call, from: from, fails: fails}
				})
				named += len(suite.Record(t, func(t suite.T) { storeAll(t, h) }))
			}
		}
		if named == 0 {
			t.Errorf("a store whose %s breaks passed every check", call)
		}
	}
}
