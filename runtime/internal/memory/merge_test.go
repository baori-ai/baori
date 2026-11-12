package memory_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

const notesShape = `{"type":"object","properties":{"lastTopic":{"type":"string","maxLength":200},` +
	`"contacts":{"type":"number","default":0},"topics":{"type":"array","items":{"type":"string"},` +
	`"maxItems":3,"default":[]}}}`

const (
	refund    = "refund"
	contacts  = "contacts"
	topics    = "topics"
	lastTopic = "lastTopic"
	opFirst   = "op-1"
	opSecond  = "op-2"
	seen      = "seen"
	tags      = "tags"
)

func start() time.Time {
	return time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC)
}

func shape(t *testing.T) memory.Shape {
	t.Helper()
	parsed, err := memory.ShapeOf(json.RawMessage(notesShape))
	if err != nil {
		t.Fatalf("reading the shape: %v", err)
	}
	return parsed
}

func writer(at time.Time) memory.Writer {
	return memory.Writer{Now: at, Run: "run_1", Agent: refund, AgentVersion: "1.2.0"}
}

func remember(t *testing.T, body wire.Body, found bool, write memory.Write, at time.Time) (wire.Body, bool) {
	t.Helper()
	return memory.Merge(body, found, write, shape(t), writer(at))
}

func TestMemoryGuard1IncrementAndAppendCountOnceWhenRetried(t *testing.T) {
	write := memory.Write{
		Op: opFirst, Fields: map[string]any{topics: refund}, Increment: []string{contacts},
		Append: []string{topics},
	}
	body, applied := remember(t, wire.Body{}, false, write, start())
	if !applied {
		t.Fatal("the first write did not apply")
	}
	again, applied := remember(t, body, true, write, start().Add(time.Minute))
	if applied || !reflect.DeepEqual(again, body) {
		t.Fatalf("a retry with the same operation id changed the record: %+v", again.Fields)
	}
	if body.Fields[contacts] != 1.0 || !reflect.DeepEqual(body.Fields[topics], []any{refund}) {
		t.Fatalf("got %v, want contacts 1 and one topic", body.Fields)
	}
}

func TestMemoryGuard1AnOperationIDOlderThanTheLastEightAppliesAgain(t *testing.T) {
	body, _ := remember(t, wire.Body{}, false, memory.Write{Op: opFirst, Increment: []string{contacts}}, start())
	for i := 2; i <= memory.KeptOps+1; i++ {
		body, _ = remember(t, body, true, memory.Write{Op: fmt.Sprintf("op-%d", i), Increment: []string{contacts}},
			start())
	}
	if len(body.Envelope.Ops) != memory.KeptOps || body.Envelope.Ops[0] != opSecond {
		t.Fatalf("the record keeps %v, want the last %d", body.Envelope.Ops, memory.KeptOps)
	}
	body, applied := remember(t, body, true, memory.Write{Op: opFirst, Increment: []string{contacts}}, start())
	if !applied || body.Fields[contacts] != float64(memory.KeptOps+2) {
		t.Fatalf("an operation id older than the last %d did not apply: %v", memory.KeptOps, body.Fields)
	}
}

func TestMemoryGuard2AppendStopsAtTheShapeMaximumAndDatesEachItem(t *testing.T) {
	body, _ := remember(t, wire.Body{}, false, memory.Write{
		Op: opFirst, Fields: map[string]any{topics: []any{"a", "b"}}, Append: []string{topics},
	}, start())
	later := start().Add(time.Hour)
	body, _ = remember(t, body, true, memory.Write{
		Op: opSecond, Fields: map[string]any{topics: []any{"c", "d"}}, Append: []string{topics},
	}, later)
	if !reflect.DeepEqual(body.Fields[topics], []any{"a", "b", "c"}) {
		t.Fatalf("got %v, want the list to stop at 3 items", body.Fields[topics])
	}
	want := []time.Time{start(), start(), later}
	if !reflect.DeepEqual(body.Envelope.Dates[topics], want) {
		t.Fatalf("got dates %v, want %v from the guard's clock", body.Envelope.Dates[topics], want)
	}
}

func TestMemoryMergeIsLastWriteWinsAndNullRemovesAField(t *testing.T) {
	body, _ := remember(t, wire.Body{}, false,
		memory.Write{Op: opFirst, Fields: map[string]any{lastTopic: refund, contacts: 4.0}}, start())
	body, _ = remember(t, body, true, memory.Write{Op: opSecond, Fields: map[string]any{lastTopic: "delivery"}}, start())
	if body.Fields[lastTopic] != "delivery" || body.Fields[contacts] != 4.0 {
		t.Fatalf("got %v, want the later topic and the untouched count", body.Fields)
	}
	body, _ = remember(t, body, true, memory.Write{Op: "op-3", Fields: map[string]any{lastTopic: nil}}, start())
	if _, kept := body.Fields[lastTopic]; kept {
		t.Fatalf("null did not remove the field: %v", body.Fields)
	}
}

func TestMemoryRule12EveryRecordSaysWhenWhichRunAndWhichAgentVersionWroteIt(t *testing.T) {
	at := time.Date(2026, 11, 12, 10, 0, 0, 0, time.FixedZone("CET", 3600))
	body, _ := remember(t, wire.Body{}, false, memory.Write{Op: opFirst, Increment: []string{contacts}}, at)
	got := body.Envelope
	if !got.Written.Equal(at) || got.Written.Location() != time.UTC || got.Run != "run_1" || got.Agent != refund ||
		got.AgentVersion != "1.2.0" || got.Trust == nil {
		t.Fatalf("got envelope %+v", got)
	}
}

func TestMemoryRecallReturnsTheShapeDefaultsUnderWhatIsStored(t *testing.T) {
	fresh := memory.Recall(wire.Body{}, false, shape(t))
	if !reflect.DeepEqual(fresh, map[string]any{contacts: 0.0, topics: []any{}}) {
		t.Fatalf("a subject seen for the first time got %v, want the defaults", fresh)
	}
	stored := wire.Body{Fields: map[string]any{contacts: 2.0, lastTopic: refund}}
	got := memory.Recall(stored, true, shape(t))
	want := map[string]any{contacts: 2.0, lastTopic: refund, topics: []any{}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if empty := memory.Recall(wire.Body{}, false, memory.Shape{}); len(empty) != 0 || empty == nil {
		t.Fatalf("a shape with no defaults gave %v", empty)
	}
}

func TestMemoryAShapeThatCannotBeReadIsRefused(t *testing.T) {
	if _, err := memory.ShapeOf(json.RawMessage(`[`)); err == nil {
		t.Fatal("a broken shape was read")
	}
}

func TestMemoryAnAppendOfNothingOrOfAPlainValueOnAnUncappedList(t *testing.T) {
	open := memory.Shape{Defaults: map[string]any{}, MaxItems: map[string]int{}}
	body, _ := memory.Merge(wire.Body{}, false, memory.Write{
		Op: opFirst, Fields: map[string]any{tags: nil, seen: "a"}, Append: []string{tags, seen},
	}, open, writer(start()))
	if !reflect.DeepEqual(body.Fields, map[string]any{tags: []any(nil), seen: []any{"a"}}) {
		t.Fatalf("got %v", body.Fields)
	}
}
