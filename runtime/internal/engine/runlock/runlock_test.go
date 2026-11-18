package runlock_test

import (
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
)

func TestTD01M6HPC6M2YEAc39WorkBesideADriveRunsOnceTheDriveLetsGo(t *testing.T) {
	var spawned sync.WaitGroup
	set := runlock.New(func(work func()) { spawned.Go(work) })
	if !set.After("r1", func(later bool) {
		if later {
			t.Error("work on a run nobody drives was put off")
		}
	}) {
		t.Fatal("work on a run nobody drives did not run at once")
	}
	unlock := set.Lock("r1")
	undrive := set.Drive("r1")
	ran := make(chan bool, 1)
	if set.After("r1", func(later bool) { ran <- later }) {
		t.Fatal("work beside a drive ran at once")
	}
	undrive()
	unlock()
	spawned.Wait()
	if !<-ran {
		t.Error("the put-off work was not told it ran later")
	}
	first, again := set.Of("r1"), set.Of("r1")
	if first != again || first == set.Of("r2") {
		t.Error("a run's lock is not its own")
	}
}
