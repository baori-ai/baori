package memory_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

func TestMemoryGuard5AFieldFromUntrustedInputComesBackUntrustedInALaterRun(t *testing.T) {
	first := memory.Write{
		Op: opFirst, Fields: map[string]any{lastTopic: "please refund me"}, Increment: []string{contacts},
		Untrusted: []string{lastTopic, contacts},
	}
	body, _ := remember(t, wire.Body{}, false, first, start())
	later, _ := remember(t, body, true, memory.Write{Op: opSecond, Increment: []string{contacts}},
		start().Add(24*time.Hour))
	if got := memory.Untrusted(later, true); !reflect.DeepEqual(got, []string{lastTopic}) {
		t.Fatalf("got untrusted %v, want only the topic", got)
	}
	if later.Envelope.Trust[contacts] != wire.TrustTrusted {
		t.Fatalf("an increment is labelled %q", later.Envelope.Trust[contacts])
	}
}

func TestMemoryGuard5ATrustedWriteOverAnUntrustedFieldMakesItTrusted(t *testing.T) {
	body, _ := remember(t, wire.Body{}, false,
		memory.Write{Op: opFirst, Fields: map[string]any{lastTopic: "x"}, Untrusted: []string{lastTopic}}, start())
	body, _ = remember(t, body, true, memory.Write{Op: opSecond, Fields: map[string]any{lastTopic: refund}}, start())
	if got := memory.Untrusted(body, true); len(got) != 0 {
		t.Fatalf("got untrusted %v after a trusted write", got)
	}
	body, _ = remember(t, body, true, memory.Write{Op: "op-3", Fields: map[string]any{lastTopic: nil}}, start())
	if _, labelled := body.Envelope.Trust[lastTopic]; labelled {
		t.Fatalf("a removed field kept its label: %v", body.Envelope.Trust)
	}
}

func TestMemoryGuard5AnAppendedListStaysUntrustedOnceItHoldsUntrustedItems(t *testing.T) {
	body, _ := remember(t, wire.Body{}, false, memory.Write{
		Op: opFirst, Fields: map[string]any{topics: "x"}, Append: []string{topics}, Untrusted: []string{topics},
	}, start())
	body, _ = remember(t, body, true, memory.Write{
		Op: opSecond, Fields: map[string]any{topics: refund}, Append: []string{topics},
	}, start())
	if got := memory.Untrusted(body, true); !reflect.DeepEqual(got, []string{topics}) {
		t.Fatalf("got untrusted %v", got)
	}
	fresh, _ := remember(t, wire.Body{}, false, memory.Write{
		Op: opFirst, Fields: map[string]any{topics: refund}, Append: []string{topics},
	}, start())
	if fresh.Envelope.Trust[topics] != wire.TrustTrusted {
		t.Fatalf("a trusted append is labelled %q", fresh.Envelope.Trust[topics])
	}
}

func TestMemoryGuard5ARecordNotFoundAndAShapeDefaultAreTrusted(t *testing.T) {
	stored := wire.Body{Envelope: wire.Envelope{Trust: map[string]string{lastTopic: wire.TrustUntrusted}}}
	if got := memory.Untrusted(stored, false); got != nil {
		t.Fatalf("a record not found gave %v", got)
	}
	if got := memory.Untrusted(stored, true); got != nil {
		t.Fatalf("a label with no field gave %v", got)
	}
}

func TestMemoryAShapeNamesItsPersonalFields(t *testing.T) {
	parsed, err := memory.ShapeOf([]byte(`{"properties":{"email":{"type":"string","dataClass":"personal"},` +
		`"topic":{"type":"string"}}}`))
	if err != nil || !reflect.DeepEqual(parsed.Personal, map[string]bool{"email": true}) {
		t.Fatalf("got %v, %v", parsed.Personal, err)
	}
}
