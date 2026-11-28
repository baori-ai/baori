package lambdart_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// AC-11 (SV-21): an async self-invoke whose event body is a branch wake, as the guard's self-invoker sends it, is
// handed to the guard's wake handler once as that wake, and answered handled, so its keyed branch handler runs it.
//
// @obligation SV-21
// @obligation AC-11
func TestWakeAC11AnAsyncBranchWakeEventReachesTheGuardsKeyedHandlerOnce(t *testing.T) {
	g := newGuardWake()
	wake, err := wakes.ForBranch(wakes.BranchKey{Run: "run_a", Group: "both", Branch: 1}, wakeSlot())
	if err != nil {
		t.Fatal(err)
	}
	ran := []string{}
	g.handler.Keyed = map[string]func(context.Context, string) error{
		wakes.BranchPrefix: func(_ context.Context, name string) error {
			ran = append(ran, name)
			return nil
		},
	}
	event, err := json.Marshal(wakes.Payload{Kind: wake.Kind, Name: wake.Name, At: wake.At.Format(time.RFC3339)})
	if err != nil {
		t.Fatal(err)
	}
	api := newFakeAPI(t, queued{id: "b", deadline: time.Now().Add(time.Minute), event: string(event)})
	once(t, lambdaWithWake(api, untouchedGuard(t), g))
	if a := api.answered("b"); a.kind != kindReply || string(a.raw) != wakeHandled {
		t.Fatalf("the branch wake got %+v %s", a, a.raw)
	}
	if len(ran) != 1 || ran[0] != wake.Name {
		t.Errorf("the keyed branch handler ran for %v, want %s once", ran, wake.Name)
	}
}
