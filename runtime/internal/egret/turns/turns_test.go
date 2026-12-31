package turns_test

import (
	"slices"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/baori-ai/baori/runtime/internal/egret/turns"
)

// The urgent ones go first and each kind keeps its order, another name never waits, and a lock nobody holds is free.
func TestAnUrgentCallerGoesBeforeAllThatOnlyWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var locks turns.Locks
		var order []string
		var all sync.WaitGroup
		held := locks.Take("one", false)
		for i, name := range []string{"c", "d", "a", "b"} {
			all.Go(func() {
				defer locks.Take("one", i > 1)()
				order = append(order, name)
			})
			synctest.Wait()
		}
		locks.Take("another", false)()
		if len(order) != 0 {
			t.Fatalf("%v went while the lock was held", order)
		}
		held()
		all.Wait()
		if want := []string{"a", "b", "c", "d"}; !slices.Equal(order, want) {
			t.Fatalf("the turns were %v, want %v", order, want)
		}
		locks.Take("one", false)()
	})
}
