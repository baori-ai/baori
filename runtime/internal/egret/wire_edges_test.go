package egret

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

const envelopeText = `{"payloadType":"statement"}`

func TestAReplyRoundTripsEachDocumentAsItsEnvelopeOrItsText(t *testing.T) {
	sent := Reply{
		IntervalSeconds: 60, Statement: envelopeText, KeyRotation: "a.b.c",
		ContractVersion: ContractVersion,
	}
	raw, err := json.Marshal(sent)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]json.RawMessage
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	if string(wire["statement"]) != envelopeText || string(wire["key_rotation"]) != `"a.b.c"` {
		t.Fatalf("got %s, want the envelope as an object and the other text as a string", raw)
	}
	if _, present := wire["desired"]; present {
		t.Fatalf("a removed field was written: %s", raw)
	}
	var back Reply
	if err := json.Unmarshal(raw, &back); err != nil || back.Statement != sent.Statement ||
		back.KeyRotation != sent.KeyRotation {
		t.Fatalf("got %+v, %v, want the documents back", back, err)
	}
}

func TestOnlyTheNamedRefusalCodesAreNamed(t *testing.T) {
	for code, want := range map[string]bool{
		string(dsse.CodeWrongKey): true, ErrWindow.Code: true, ErrContractVersion.Code: true, "something-else": false,
	} {
		if namedCode(code) != want {
			t.Errorf("%s: got %v, want %v", code, !want, want)
		}
	}
}

func TestAKeptDocumentIsCheckedWithoutItsWindow(t *testing.T) {
	root, doc := newKey(t), newKey(t)
	old := signDoc(t, doc, "k", time.Unix(0, 0), 1)
	var into docClaims
	if _, err := VerifyKept(pinnedOf(root, doc, "k"), dsse.PayloadTypeC9DesiredState, old, &into); err != nil {
		t.Fatalf("got %v, want a kept document that is long expired to verify", err)
	}
	if _, err := VerifyKept(pinnedOf(root, newKey(t), "k"), dsse.PayloadTypeC9DesiredState, old, &into); err == nil {
		t.Fatal("a kept document under another key verified")
	}
}

func TestSecretReadsTheNamedValue(t *testing.T) {
	env := func(name string) string { return map[string]string{"TOKEN": "value"}[name] }
	if got := Secret(env, "TOKEN"); got != "value" {
		t.Fatalf("got %q, want the value", got)
	}
}

func TestWithNoStoreTheSequenceRisesInMemory(t *testing.T) {
	client, err := NewClient("https://egret.example", requestKey(t), fixedClock{now: time.Unix(1000, 0)}, nil,
		nonceSource())
	if err != nil {
		t.Fatal(err)
	}
	c := NewConnector(client, nil, fixedClock{now: time.Unix(1000, 0)}, wakes.Inside{}, noSpread())
	first, second := c.nextSequence(dsse.PayloadTypeC9SyncCall), c.nextSequence(dsse.PayloadTypeC9SyncCall)
	if second <= first {
		t.Fatalf("got %d then %d, want a rising sequence", first, second)
	}
}
