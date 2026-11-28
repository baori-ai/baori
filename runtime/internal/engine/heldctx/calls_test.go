package heldctx_test

import (
	"context"
	"log/slog"
	"reflect"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/heldctx"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// caller is a worker that answers /map and /execute with the context and held name each call carried.
type caller struct{ holder }

func (*caller) Map(_ context.Context, req wire.MapRequest) (wire.MapResponse, error) {
	return wire.MapResponse{Input: map[string]any{"context": req.Context, "held": req.Held != nil}}, nil
}

func (*caller) Execute(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
	return wire.ExecuteResponse{Output: map[string]any{"context": req.Context, "held": req.Held != nil}}, nil
}

func TestDriveOfKeepsTheWorkerOnlyWhenItCanHold(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	if d := heldctx.DriveOf("run-held", &caller{}, logger); d.Holder == nil || d.Run != "run-held" || d.Logger != logger {
		t.Fatalf("a worker that holds gave %+v", d)
	}
	if d := heldctx.DriveOf("run-held", struct{}{}, logger); d.Holder != nil {
		t.Fatalf("a worker that cannot hold gave holder %v", d.Holder)
	}
}

func TestMapAndExecuteCarryTheContextSendGives(t *testing.T) {
	w := &caller{}
	cases := map[string]struct {
		size int
		held bool
	}{"a small shared context": {size: 8}, "a big shared context": {size: heldctx.SlimFrom, held: true}}
	for name, c := range cases {
		var contexts heldctx.Contexts
		s := item(c.size)
		mapped, err := contexts.Map(context.Background(), drive(w), s, w, wire.MapRequest{Path: "p"})
		if err != nil {
			t.Fatal(err)
		}
		ran, err := contexts.Execute(context.Background(), drive(w), s, w, wire.ExecuteRequest{Path: "p"})
		if err != nil {
			t.Fatal(err)
		}
		for call, answer := range map[string]any{"map": mapped.Input, "execute": ran.Output} {
			got, _ := answer.(map[string]any)
			sent := heldctx.Sent{Values: got["context"].(map[string]any)}
			if got["held"] == true {
				sent.Held = &wire.HeldContext{}
			}
			if got["held"] != c.held || !reflect.DeepEqual(full(s, sent), s.Snapshot()) {
				t.Errorf("%s, %s: carried %v", name, call, got)
			}
		}
	}
}
