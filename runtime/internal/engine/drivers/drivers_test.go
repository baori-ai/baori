package drivers_test

import (
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/drivers"
)

func TestWaitReturnsAtOnceWhenNoDriverIsLive(t *testing.T) {
	drivers.New().Wait()
}

func TestADriverStartedWhileWaitIsWaitingIsWaitedFor(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		set := drivers.New()
		hold := make(chan struct{})
		var later atomic.Bool
		set.Go(func() {
			<-hold
			set.Go(func() {
				time.Sleep(time.Millisecond)
				later.Store(true)
			})
		})
		waited := make(chan struct{})
		go func() {
			set.Wait()
			close(waited)
		}()
		time.Sleep(time.Millisecond)
		close(hold)
		<-waited
		if !later.Load() {
			t.Fatal("Wait returned before the driver started while it waited had ended")
		}
	})
}
