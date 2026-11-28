package engine_test

import (
	"log/slog"
	"sync/atomic"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// TestAC1StartRecordsTheDeliveryAddressOnTheRunAndNoneWhenNotAsked proves the W0 seam StartRequest.Deliver: a run
// started with an address name records Run.Delivery with that name and its stable id, not yet pending; a run started
// without one records no delivery, as today.
func TestAC1StartRecordsTheDeliveryAddressOnTheRunAndNoneWhenNotAsked(t *testing.T) {
	inBubble(t, func(b *bench) {
		e := engine.New(engine.Options{
			Store: b.store, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: slog.New(slog.DiscardHandler),
		})
		b.t.Cleanup(e.Close)
		var calls atomic.Int32
		counted(b, "first", &calls, nil)
		asked, err := e.Start(engine.StartRequest{Plan: planOf(b.t, firstTool), Deliver: "billing"})
		if err != nil {
			t.Fatal(err)
		}
		plain, err := e.Start(engine.StartRequest{Plan: planOf(b.t, firstTool)})
		if err != nil {
			t.Fatal(err)
		}
		e.Wait()
		run, _, err := b.store.LoadRun(asked)
		if err != nil {
			t.Fatal(err)
		}
		want := store.Delivery{Address: "billing", ID: store.DeliveryID(asked, "billing")}
		if run.Delivery == nil || *run.Delivery != want {
			t.Fatalf("delivery = %+v, want %+v", run.Delivery, want)
		}
		other, _, err := b.store.LoadRun(plain)
		if err != nil {
			t.Fatal(err)
		}
		if other.Delivery != nil {
			t.Fatalf("a run started without Deliver recorded %+v", other.Delivery)
		}
	})
}
