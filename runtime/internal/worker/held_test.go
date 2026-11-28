package worker_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

func digestOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

const heldText = `{"gather":{"lines":[1,2,3]}}`

// FR-18: a held context, sent once, is laid under each call that names it; a call naming one the worker does not
// hold comes back as context-unknown.
func TestAC39AHeldContextIsLaidUnderEachCallAndAMissIsContextUnknown(t *testing.T) {
	client, stub := serveStub(t)
	ctx := context.Background()
	text := heldText
	var got map[string]any
	execute := func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		got = req.Context
		return wire.ExecuteResponse{}, nil
	}
	stub.On(stepPath, workertest.Script{Execute: execute})
	if _, err := client.Hold(ctx, wire.HoldRequest{Run: "r", Digest: digestOf(text), Text: text}); err != nil {
		t.Fatalf("hold: %v", err)
	}
	named := &wire.HeldContext{Run: "r", Digest: digestOf(text)}
	req := wire.ExecuteRequest{Path: stepPath, Context: map[string]any{"item": 2.0}, Held: named}
	if _, err := client.Execute(ctx, req); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if got["item"] != 2.0 || got["gather"] == nil {
		t.Errorf("the step read %v, want the held context with the item laid over it", got)
	}
	if raw := string(stub.Calls()[0].Raw); !strings.Contains(raw, `"gather"`) || strings.Contains(raw, `"held"`) {
		t.Errorf("the recorded call %s does not show the held context laid in", raw)
	}
	if _, err := client.Drop(ctx, wire.DropRequest{Run: "r"}); err != nil {
		t.Fatalf("drop: %v", err)
	}
	if _, err := client.Execute(ctx, req); !errors.Is(err, wire.ErrContextUnknown) {
		t.Errorf("after the drop: got %v, want context-unknown", err)
	}
}

func TestAC39AContextTextThatIsNotItsDigestOrNoObjectIsNotHeld(t *testing.T) {
	client, _ := serveStub(t)
	ctx := context.Background()
	if _, err := client.Hold(ctx, wire.HoldRequest{Run: "r", Digest: digestOf("{}"), Text: heldText}); err == nil {
		t.Error("a text that is not the bytes of its digest was held")
	}
	if _, err := client.Hold(ctx, wire.HoldRequest{Run: "r", Digest: digestOf("[]"), Text: "[]"}); err == nil {
		t.Error("a text that is no JSON object was held")
	}
}

func TestAConflictThatIsNotContextUnknownStaysARefusal(t *testing.T) {
	client, stub := serveStub(t)
	stub.On(stepPath, workertest.Script{Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		return wire.ExecuteResponse{}, &workertest.RawAnswer{Status: http.StatusConflict, Body: `{"contextUnknown":false}`}
	}})
	_, err := client.Execute(context.Background(), wire.ExecuteRequest{Path: stepPath})
	if err == nil || errors.Is(err, wire.ErrContextUnknown) {
		t.Errorf("got %v, want a plain refusal", err)
	}
}
