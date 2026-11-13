package memory_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

func topicOf(length int) memory.Write {
	return memory.Write{Op: opFirst, Fields: map[string]any{lastTopic: strings.Repeat("x", length)}}
}

func capShape(t *testing.T, maxKb int) memory.Shape {
	t.Helper()
	parsed := shape(t)
	parsed.MaxKb = maxKb
	return parsed
}

func exactlyAtTheCap(t *testing.T) (memory.Write, memory.Shape) {
	t.Helper()
	roomy := capShape(t, 64)
	base, _, err := memory.Remember(wire.Body{}, false, topicOf(0), roomy, writer(start()))
	if err != nil {
		t.Fatalf("an empty topic was refused: %v", err)
	}
	return topicOf(memory.DefaultMaxKb*1024 - memory.Size(base)), capShape(t, 0)
}

func TestMemoryGuard3AWriteExactlyToTheCapIsAcceptedAndOneByteOverIsRefused(t *testing.T) {
	write, capped := exactlyAtTheCap(t)
	body, applied, err := memory.Remember(wire.Body{}, false, write, capped, writer(start()))
	if err != nil || !applied || memory.Size(body) != memory.DefaultMaxKb*1024 {
		t.Fatalf("a write of exactly the cap: applied %v, %d bytes, %v", applied, memory.Size(body), err)
	}
	over := topicOf(len(write.Fields[lastTopic].(string)) + 1)
	kept, applied, err := memory.Remember(wire.Body{}, false, over, capped, writer(start()))
	if !errors.Is(err, memory.ErrTooLarge) || applied || !reflect.DeepEqual(kept, wire.Body{}) {
		t.Fatalf("one byte over: applied %v, %v", applied, err)
	}
	if !strings.Contains(err.Error(), "2049 bytes and its cap is 2 KB (2048 bytes), so nothing was written") {
		t.Fatalf("got the sentence %q", err)
	}
}

func TestMemoryGuard3AnIncrementOrAppendPastTheCapLeavesTheStoredRecordUnchanged(t *testing.T) {
	write, capped := exactlyAtTheCap(t)
	stored, _, err := memory.Remember(wire.Body{}, false, write, capped, writer(start()))
	if err != nil {
		t.Fatalf("a write of exactly the cap was refused: %v", err)
	}
	for _, next := range []memory.Write{
		{Op: opSecond, Increment: []string{contacts}},
		{Op: opSecond, Fields: map[string]any{topics: "a"}, Append: []string{topics}},
	} {
		kept, applied, err := memory.Remember(stored, true, next, capped, writer(start()))
		if !errors.Is(err, memory.ErrTooLarge) || applied || !reflect.DeepEqual(kept, stored) {
			t.Fatalf("%+v past the cap: applied %v, %v", next, applied, err)
		}
	}
}

func TestMemoryGuard3ARetryChangesNothingAndCountsNoBytes(t *testing.T) {
	write, capped := exactlyAtTheCap(t)
	stored, _, _ := memory.Remember(wire.Body{}, false, write, capped, writer(start()))
	again, applied, err := memory.Remember(stored, true, write, capped, writer(start()))
	if err != nil || applied || !reflect.DeepEqual(again, stored) {
		t.Fatalf("a retry at the cap: applied %v, %v", applied, err)
	}
}

func TestMemoryGuard3ARecordThatCannotBeMeasuredCountsNothing(t *testing.T) {
	if size := memory.Size(wire.Body{Fields: map[string]any{lastTopic: make(chan int)}}); size != 0 {
		t.Fatalf("got %d", size)
	}
}
