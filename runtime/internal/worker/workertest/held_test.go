package workertest_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const heldRun = "run-1"

// holding gives a stub that holds one context for heldRun and the name a call uses for it.
func holding(t *testing.T, text string) (*workertest.Stub, *wire.HeldContext) {
	t.Helper()
	sum := sha256.Sum256([]byte(text))
	digest := hex.EncodeToString(sum[:])
	s := workertest.New()
	resp, err := s.Hold(context.Background(), wire.HoldRequest{Run: heldRun, Digest: digest, Text: text})
	if err != nil || !resp.Held {
		t.Fatalf("hold gave %+v (%v)", resp, err)
	}
	return s, &wire.HeldContext{Run: heldRun, Digest: digest}
}

func TestTheStubRefusesAContextWhoseDigestOrTextIsWrong(t *testing.T) {
	s := workertest.New()
	if _, err := s.Hold(context.Background(), wire.HoldRequest{Run: heldRun, Digest: "00", Text: "{}"}); err == nil {
		t.Fatal("a digest that is not the text's was held")
	}
	sum := sha256.Sum256([]byte("[1]"))
	req := wire.HoldRequest{Run: heldRun, Digest: hex.EncodeToString(sum[:]), Text: "[1]"}
	if _, err := s.Hold(context.Background(), req); err == nil {
		t.Fatal("a context that is not a JSON object was held")
	}
	if holds, _ := s.Holds(); holds != 0 || s.HeldRuns() != 0 {
		t.Fatalf("a refused context was counted: %d holds, %d runs", holds, s.HeldRuns())
	}
}

func TestACallNamingAHeldContextReadsItWithItsOwnValuesOver(t *testing.T) {
	s, named := holding(t, `{"input":"ticket","order":40}`)
	var seen map[string]any
	execute := func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		seen = req.Context
		return wire.ExecuteResponse{}, nil
	}
	s.On(stepPath, workertest.Script{Execute: execute})
	ctx := context.Background()
	own := map[string]any{"order": 41.0}
	if _, err := s.Execute(ctx, wire.ExecuteRequest{Path: stepPath, Context: own, Held: named}); err != nil {
		t.Fatal(err)
	}
	if seen["input"] != "ticket" || seen["order"] != 41.0 {
		t.Fatalf("the step read %v, want the held input with its own order", seen)
	}
	calls := []func() error{
		func() error { _, err := s.Map(ctx, wire.MapRequest{Path: stepPath, Held: named}); return err },
		func() error {
			_, err := s.Condition(ctx, wire.ConditionRequest{Path: stepPath, Held: named})
			return err
		},
		func() error { _, err := s.Output(ctx, wire.OutputRequest{Path: stepPath, Held: named}); return err },
	}
	for _, call := range calls {
		if err := call(); err != nil {
			t.Fatal(err)
		}
	}
	for _, call := range s.Calls() {
		var request map[string]any
		if err := json.Unmarshal(call.Raw, &request); err != nil || request["held"] != nil {
			t.Fatalf("the recorded %s call is %s (%v), want no held name", call.Endpoint, call.Raw, err)
		}
		if got, _ := request["context"].(map[string]any); got["input"] != "ticket" {
			t.Fatalf("the recorded %s call has context %v, want the held one laid in", call.Endpoint, got)
		}
	}
}

func TestACallNamingAContextTheStubDoesNotHoldIsContextUnknown(t *testing.T) {
	s, named := holding(t, `{"input":"ticket"}`)
	s.Forget()
	ctx := context.Background()
	calls := []func() error{
		func() error { _, err := s.Map(ctx, wire.MapRequest{Path: stepPath, Held: named}); return err },
		func() error { _, err := s.Execute(ctx, wire.ExecuteRequest{Path: stepPath, Held: named}); return err },
		func() error {
			_, err := s.Condition(ctx, wire.ConditionRequest{Path: stepPath, Held: named})
			return err
		},
		func() error { _, err := s.Output(ctx, wire.OutputRequest{Path: stepPath, Held: named}); return err },
	}
	for _, call := range calls {
		if err := call(); !errors.Is(err, wire.ErrContextUnknown) {
			t.Fatalf("got %v, want context-unknown", err)
		}
	}
	if holds, unknown := s.Holds(); holds != 1 || unknown != len(calls) || len(s.Calls()) != 0 {
		t.Fatalf("got %d holds, %d unknown and %d calls", holds, unknown, len(s.Calls()))
	}
}

func TestADropForgetsOnlyThatRunsContexts(t *testing.T) {
	s, _ := holding(t, `{"input":"ticket"}`)
	sum := sha256.Sum256([]byte("{}"))
	other := wire.HoldRequest{Run: "run-2", Digest: hex.EncodeToString(sum[:]), Text: "{}"}
	if _, err := s.Hold(context.Background(), other); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Drop(context.Background(), wire.DropRequest{Run: heldRun}); err != nil || s.HeldRuns() != 1 {
		t.Fatalf("after the drop the stub holds %d runs (%v), want 1", s.HeldRuns(), err)
	}
}

func TestOverHTTPTheStubCountsBytesAndAnswersContextUnknownWith409(t *testing.T) {
	s, named := holding(t, `{"input":"ticket"}`)
	s.Forget()
	server := httptest.NewServer(s.Handler())
	defer server.Close()
	body, err := json.Marshal(wire.MapRequest{Path: stepPath, Held: named})
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, server.URL+workertest.EndpointMap,
		strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var answer map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&answer)
	if resp.StatusCode != http.StatusConflict || answer["contextUnknown"] != true {
		t.Fatalf("answered %d %v, want 409 with contextUnknown", resp.StatusCode, answer)
	}
	if got := s.Received(); got != int64(len(body)) {
		t.Fatalf("the stub counted %d bytes, want %d", got, len(body))
	}
}
