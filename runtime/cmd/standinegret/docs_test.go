package main

import (
	"crypto"
	"encoding/base64"
	"encoding/json"
	"io/fs"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

const (
	canaryEmail = "canary.person@example.invalid"
	canaryPhone = "+31600000000"
)

func payloadOfEnvelope(t *testing.T, raw string) []byte {
	t.Helper()
	var envelope dsse.Envelope
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		t.Fatalf("not an envelope: %v", err)
	}
	payload, err := base64.StdEncoding.DecodeString(envelope.Payload)
	if err != nil {
		t.Fatalf("payload does not read: %v", err)
	}
	return payload
}

func standInDocuments(t *testing.T, policy []byte) (*documents, *receiver) {
	t.Helper()
	key := newKey(t)
	docs, err := newDocuments(key, "production", image{digest: "sha256:" + strings.Repeat("b", 64)}, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if policy != nil {
		docs.policy = trustPolicyRef(policy)
	}
	return docs, &receiver{pinned: egret.NewPinned(nil, map[string]crypto.PublicKey{pinnedKid: key.Public()})}
}

// @obligation AC-11
// AC-11: the desired state the stand-in sends carries the digest of its stand-in policy payload and a sequence of at
// least one, nothing else under trust_policy, and the connector's checks accept it.
func TestStandInDesiredStateCarriesThePolicyDigestAndSequenceOnly(t *testing.T) {
	docs, connector := standInDocuments(t, nil)
	raw, _, err := docs.forMode(modeGood)
	if err != nil {
		t.Fatal(err)
	}
	code, desired := connector.take(raw)
	if code != applied {
		t.Fatalf("the connector gave %s, want applied", code)
	}
	want := digestOf(trustPolicyPayload(time.Now()))
	if desired.TrustPolicy.Sequence < 1 || !strings.HasPrefix(desired.TrustPolicy.Digest, "sha256:") ||
		len(desired.TrustPolicy.Digest) != len(want) {
		t.Fatalf("got %+v, want a sha256 digest and a sequence of at least 1", desired.TrustPolicy)
	}
	var shape struct {
		TrustPolicy map[string]json.RawMessage `json:"trust_policy"`
	}
	if err := json.Unmarshal(payloadOfEnvelope(t, raw), &shape); err != nil || len(shape.TrustPolicy) != 2 {
		t.Fatalf("trust_policy holds %v, want its digest and sequence only: %v", shape.TrustPolicy, err)
	}
}

// @obligation AC-12
// AC-12: a stand-in policy whose reach lists hold a canary email and number is named by its digest alone, so neither
// canary nor any policy payload type or envelope appears in a desired state the stand-in sends or keeps, in the
// conformance sample or in any C9 kit case payload.
func TestAc12NoPolicyBodyEntersADesiredStateTheSampleOrTheKit(t *testing.T) {
	policy := []byte(`{"reach":["` + canaryEmail + `","` + canaryPhone + `"]}`)
	docs, connector := standInDocuments(t, policy)
	texts := []string{}
	for _, mode := range []string{modeGood, modeOlder, modeReplay, modeOffList} {
		raw, _, err := docs.forMode(mode)
		if err != nil {
			t.Fatal(err)
		}
		texts = append(texts, raw, string(payloadOfEnvelope(t, raw)))
	}
	_, kept := connector.take(texts[0])
	keptBytes, _ := json.Marshal(kept)
	texts = append(texts, string(keptBytes), readContract(t, "conformance/samples/desired-state.json"))
	var kit struct {
		Cases []struct {
			Input string `json:"input"`
		} `json:"cases"`
	}
	if err := json.Unmarshal([]byte(readContract(t, "conformance/kit.json")), &kit); err != nil {
		t.Fatal(err)
	}
	for _, one := range kit.Cases {
		if strings.HasPrefix(one.Input, "{") {
			texts = append(texts, string(payloadOfEnvelope(t, one.Input)))
		}
	}
	for _, text := range texts {
		for _, banned := range []string{canaryEmail, canaryPhone, "reach", "trust-policy", `"envelope"`} {
			if strings.Contains(text, banned) {
				t.Fatalf("%q holds %q", text[:min(len(text), 80)], banned)
			}
		}
	}
}

func readContract(t *testing.T, name string) string {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("../../../packages/contract"), name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
