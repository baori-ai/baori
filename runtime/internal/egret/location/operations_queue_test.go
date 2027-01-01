package location

import (
	"sync"
	"testing"
	"testing/synctest"
)

// A cloud that never answers keeps one operation in hand and more in the queue behind it. A stop is done right after
// the one in hand, so it waits for one limit at most, and the others go on after it in the order they came.
//
// @obligation AC-82
func TestAC82AStopGoesBeforeEveryOperationThatOnlyWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newOpsRig(t)
		r.cloud.hang = make(chan struct{})
		var asked sync.WaitGroup
		for range 3 {
			doc := r.ask(OpDatabaseWake)
			asked.Go(func() { r.send(t, person, doc) })
			synctest.Wait()
		}
		stop := r.ask(OpStopRaise)
		asked.Go(func() { r.send(t, person, stop) })
		synctest.Wait()
		close(r.cloud.hang)
		asked.Wait()
		r.called(t, callWake, callRaise, callWake, callWake)
	})
}
