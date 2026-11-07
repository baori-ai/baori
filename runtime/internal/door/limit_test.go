package door_test

import (
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/keys"
)

func TestAC24TheSixtyFirstCallInAWindowWaitsAndTheNextWindowPasses(t *testing.T) {
	d := newDoor(t, false)
	start := moment().Add(10 * time.Second)
	for i := 1; i <= 60; i++ {
		if got := d.Admit(refundRoute(), door.Call{Bearer: deskKey, Now: start}); !got.Passed() {
			t.Fatalf("call %d: got %+v", i, got)
		}
	}
	over := d.Admit(refundRoute(), door.Call{Bearer: deskKey, Now: start})
	if over.Status != http.StatusTooManyRequests || over.RetrySeconds() != 50 {
		t.Errorf("got %+v, want 429 retrying in 50 seconds", over)
	}
	if got := d.Admit(refundRoute(), door.Call{Bearer: keys.DevKey, Now: start}); !got.Passed() {
		t.Errorf("another caller was limited: %+v", got)
	}
	other := refundRoute()
	other.Address = "/support/other"
	if got := d.Admit(other, door.Call{Bearer: deskKey, Now: start}); !got.Passed() {
		t.Errorf("another route was limited: %+v", got)
	}
	if got := d.Admit(refundRoute(), door.Call{Bearer: deskKey, Now: start.Add(50 * time.Second)}); !got.Passed() {
		t.Errorf("the next window was limited: %+v", got)
	}
}

func TestFR49AKeylessCallUsesNoWindowAndRolledWindowsAreDropped(t *testing.T) {
	d := newDoor(t, false)
	for range 100 {
		d.Admit(refundRoute(), door.Call{Bearer: "wrong", Now: moment()})
	}
	if d.Limiter.Open() != 0 {
		t.Errorf("a refused key opened %d windows", d.Limiter.Open())
	}
	d.Admit(refundRoute(), door.Call{Bearer: deskKey, Now: moment()})
	d.Admit(refundRoute(), door.Call{Bearer: deskKey, Now: moment().Add(time.Hour)})
	if d.Limiter.Open() != 1 {
		t.Errorf("got %d windows, want the rolled one dropped", d.Limiter.Open())
	}
	if ok, _ := d.Limiter.Allow("x", openRoute(), moment()); !ok {
		t.Error("a route with no limit was limited")
	}
}

func TestAC25AParallelBurstAdmitsExactlyTheLimit(t *testing.T) {
	d := newDoor(t, false)
	var admitted atomic.Int64
	var group sync.WaitGroup
	for range 200 {
		group.Go(func() {
			if d.Admit(refundRoute(), door.Call{Bearer: deskKey, Now: moment()}).Passed() {
				admitted.Add(1)
			}
		})
	}
	group.Wait()
	if admitted.Load() != 60 {
		t.Errorf("admitted %d, want 60", admitted.Load())
	}
}
