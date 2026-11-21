package stream_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/stream"
)

const runID = "run-1"

type memory struct {
	kept map[string][]byte
	seq  int64
	fail error
}

func (m *memory) PutRef(run string, seq int64, sum string, body []byte) error {
	if m.fail != nil {
		return m.fail
	}
	m.kept[run+"/"+sum] = body
	m.seq = seq
	return nil
}

type recorder struct{ events []stream.Event }

func (r *recorder) Name() string { return "recorder" }

func (r *recorder) Publish(_ context.Context, e stream.Event) error {
	r.events = append(r.events, e)
	return nil
}

func (r *recorder) Heartbeat(context.Context, string) error { return nil }

func large(t *testing.T) json.RawMessage {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"type": "TEXT_MESSAGE_CONTENT", "runId": runID, "timestamp": 1700000000000,
		"delta": strings.Repeat("x", stream.MaxInline), "nested": map[string]any{"a": 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

type reducedBody struct {
	Type      string           `json:"type"`
	RunID     string           `json:"runId"`
	Timestamp int64            `json:"timestamp"`
	Delta     *string          `json:"delta"`
	Nested    *json.RawMessage `json:"nested"`
	Ref       stream.Reference `json:"ref"`
}

// @obligation AC-1
func TestBroadcasterSeam(t *testing.T) {
	ctx := context.Background()
	var driver stream.Broadcaster = &recorder{}
	event := stream.Event{Run: runID, Seq: 7, Type: "RUN_STARTED", Body: json.RawMessage(`{"type":"RUN_STARTED"}`)}
	if err := driver.Publish(ctx, event); err != nil || driver.Heartbeat(ctx, runID) != nil {
		t.Fatal("the recorder refused an event")
	}
	if driver.Name() != "recorder" || driver.(*recorder).events[0].Seq != 7 {
		t.Fatal("the event did not keep the hub's seq")
	}
	if stream.MaxInline != 8192 {
		t.Fatalf("MaxInline is %d, the contract freezes 8192", stream.MaxInline)
	}
	small := json.RawMessage(strings.Repeat(" ", stream.MaxInline-2) + "{}")
	if got, err := stream.Reduce(runID, 1, small, nil); err != nil || string(got) != string(small) {
		t.Fatalf("a body of MaxInline bytes was not sent inline: %v", err)
	}
}

// @obligation AC-1
func TestReduceReplacesALargeBodyByItsReference(t *testing.T) {
	store := &memory{kept: map[string][]byte{}}
	body := large(t)
	got, err := stream.Reduce("run 1", 9, body, store)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(body)
	sum := hex.EncodeToString(digest[:])
	var reduced reducedBody
	if err := json.Unmarshal(got, &reduced); err != nil {
		t.Fatal(err)
	}
	want := stream.Reference{
		Href: "/api/runs/run%201/refs/" + sum, Bytes: len(body), SHA256: sum, MediaType: stream.RefMediaType,
	}
	kept := reducedBody{Type: "TEXT_MESSAGE_CONTENT", RunID: runID, Timestamp: 1700000000000, Ref: want}
	if reduced != kept {
		t.Fatalf("the reduced body is %s, not its small fields and the reference", got)
	}
	if len(got) > stream.MaxInline || string(store.kept["run 1/"+sum]) != string(body) || store.seq != 9 {
		t.Fatal("the whole body was not kept under its reference")
	}
}

func TestReduceRefusals(t *testing.T) {
	body := large(t)
	if _, err := stream.Reduce(runID, 1, body, nil); err == nil {
		t.Fatal("a large body was sent with no store for its reference")
	}
	broken := errors.New("disk full")
	if _, err := stream.Reduce(runID, 1, body, &memory{fail: broken}); !errors.Is(err, broken) {
		t.Fatalf("a store failure was not returned: %v", err)
	}
	array := json.RawMessage("[" + strings.Repeat(`"x",`, stream.MaxInline) + `"x"]`)
	got, err := stream.Reduce(runID, 2, array, &memory{kept: map[string][]byte{}})
	if err != nil {
		t.Fatal(err)
	}
	var only map[string]json.RawMessage
	if err := json.Unmarshal(got, &only); err != nil || len(only) != 1 || only["ref"] == nil {
		t.Fatalf("a large array was not replaced by its reference alone: %s", got)
	}
}
