package dsse_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

const (
	statementType = string(dsse.PayloadTypeApprovalStatement)
	laptopID      = "laptop-a"
)

type testKey struct {
	key    dsse.Key
	signer dsse.Signer
}

func newTestKey(t *testing.T, id string) testKey {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := dsse.NewSigner(id, dsse.SchemeECDSAP256SHA256, private)
	if err != nil {
		t.Fatal(err)
	}
	return testKey{key: dsse.Key{ID: id, Scheme: dsse.SchemeECDSAP256SHA256, Public: private.Public()}, signer: signer}
}

// bundleOf signs payload with each key and writes one Sigstore bundle holding every signature, as dsseBundleOf does.
func bundleOf(t *testing.T, payloadType string, payload []byte, keys ...testKey) []byte {
	t.Helper()
	var env dsse.Envelope
	for _, k := range keys {
		raw, err := k.signer.Sign(dsse.PayloadType(payloadType), payload)
		if err != nil {
			t.Fatal(err)
		}
		var one dsse.Envelope
		if err := json.Unmarshal(raw, &one); err != nil {
			t.Fatal(err)
		}
		env.PayloadType, env.Payload = one.PayloadType, one.Payload
		env.Signatures = append(env.Signatures, one.Signatures...)
	}
	return bundleWith(t, env, map[string]any{"publicKey": map[string]any{"hint": laptopID}})
}

func bundleWith(t *testing.T, env dsse.Envelope, material map[string]any) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"mediaType": dsse.BundleMediaType, "verificationMaterial": material, "dsseEnvelope": env,
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func keySet(t *testing.T, keys ...testKey) *dsse.KeySet {
	t.Helper()
	list := make([]dsse.Key, 0, len(keys))
	for _, k := range keys {
		list = append(list, k.key)
	}
	ks, err := dsse.NewKeySet(list...)
	if err != nil {
		t.Fatal(err)
	}
	return ks
}

func codeOf(err error) dsse.Code {
	var refusal *dsse.Refusal
	if errors.As(err, &refusal) {
		return refusal.Code
	}
	return ""
}

// TestTwoSignerBundleVerifiesBothKeys proves a co-signed bundle returns both key ids and the exact payload.
//
// @obligation AC-34
func TestTwoSignerBundleVerifiesBothKeys(t *testing.T) {
	laptop, hardware := newTestKey(t, laptopID), newTestKey(t, "hardware-b")
	payload := []byte(`{"doc_type":"baori.approval-statement"}`)
	raw := bundleOf(t, statementType, payload, laptop, hardware)
	got, ids, err := dsse.VerifyBundle(raw, keySet(t, laptop, hardware), statementType)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(payload) || !slices.Equal(ids, []string{laptopID, "hardware-b"}) {
		t.Errorf("got %s from %v, want the payload from both keys", got, ids)
	}
	env, err := dsse.EnvelopeOfBundle(raw)
	if err != nil || len(env.Signatures) != 2 || env.PayloadType != statementType {
		t.Errorf("got %+v, %v; want the two-signature envelope", env, err)
	}
}

// TestDistinctKeysOnly proves two signatures by one key count once and a key carried in the bundle is never used.
//
// @obligation AC-51
func TestDistinctKeysOnly(t *testing.T) {
	laptop, stranger := newTestKey(t, laptopID), newTestKey(t, "stranger")
	payload := []byte(`{"n":1}`)
	_, ids, err := dsse.VerifyBundle(bundleOf(t, statementType, payload, laptop, laptop), keySet(t, laptop),
		statementType)
	if err != nil || !slices.Equal(ids, []string{laptopID}) {
		t.Errorf("got %v, %v; want laptop-a once", ids, err)
	}
	der, err := x509.MarshalPKIXPublicKey(stranger.key.Public)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := dsse.EnvelopeOfBundle(bundleOf(t, statementType, payload, stranger))
	if err != nil {
		t.Fatal(err)
	}
	carried := bundleWith(t, raw, map[string]any{
		"publicKey": map[string]any{"hint": "stranger", "rawBytes": base64.StdEncoding.EncodeToString(der)},
	})
	if _, _, err := dsse.VerifyBundle(carried, keySet(t, laptop), statementType); codeOf(err) != dsse.CodeWrongKey {
		t.Errorf("got %v, want wrong-key: a carried key is never trusted", err)
	}
}

// TestWrongPayloadTypeIsRefusedBeforeThePayload proves the payload type is checked before the payload is read.
//
// @obligation AC-34
func TestWrongPayloadTypeIsRefusedBeforeThePayload(t *testing.T) {
	laptop := newTestKey(t, laptopID)
	raw := bundleOf(t, string(dsse.PayloadTypeRelease), []byte("not json {"), laptop)
	if _, _, err := dsse.VerifyBundle(raw, keySet(t, laptop), statementType); codeOf(err) != dsse.CodeWrongPayloadType {
		t.Errorf("got %v, want wrong-payload-type", err)
	}
	raw = bundleOf(t, statementType, []byte("not json {"), laptop)
	if _, _, err := dsse.VerifyBundle(raw, keySet(t, laptop), statementType); codeOf(err) != dsse.CodeMalformedEnvelope {
		t.Errorf("got %v, want malformed-envelope for a verified payload that is not JSON", err)
	}
}

// TestBundleRefusalsKeepTheDSSECodes proves each refusal of a bad bundle or signature.
//
// @obligation AC-34
func TestBundleRefusalsKeepTheDSSECodes(t *testing.T) {
	laptop, hardware := newTestKey(t, laptopID), newTestKey(t, "hardware-b")
	good := bundleOf(t, statementType, []byte(`{"n":1}`), laptop, hardware)
	env, err := dsse.EnvelopeOfBundle(good)
	if err != nil {
		t.Fatal(err)
	}
	tampered := env
	tampered.Signatures = []dsse.Signature{env.Signatures[0], {KeyID: "hardware-b", Sig: env.Signatures[0].Sig}}
	cases := map[string]struct {
		raw  []byte
		want dsse.Code
	}{
		"not json":     {[]byte("{"), dsse.CodeMalformedEnvelope},
		"older bundle": {[]byte(strings.Replace(string(good), "v0.3", "v0.2", 1)), dsse.CodeMalformedEnvelope},
		"no envelope":  {[]byte(`{"mediaType":"` + dsse.BundleMediaType + `"}`), dsse.CodeMalformedEnvelope},
		"bad envelope": {
			[]byte(`{"mediaType":"` + dsse.BundleMediaType + `","dsseEnvelope":{}}`), dsse.CodeMalformedEnvelope,
		},
		"unknown signer": {bundleOf(t, statementType, []byte(`{"n":1}`), newTestKey(t, "stranger")), dsse.CodeWrongKey},
		"changed bytes":  {bundleWith(t, tampered, map[string]any{}), dsse.CodeChangedBytes},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if _, _, err := dsse.VerifyBundle(c.raw, keySet(t, laptop, hardware), statementType); codeOf(err) != c.want {
				t.Errorf("got %v, want %s", err, c.want)
			}
		})
	}
	if _, err := dsse.EnvelopeOfBundle([]byte("{")); codeOf(err) != dsse.CodeMalformedEnvelope {
		t.Errorf("got %v, want malformed-envelope", err)
	}
	badSig := `{"mediaType":"` + dsse.BundleMediaType + `","dsseEnvelope":{"payloadType":"x","payload":"e30=",` +
		`"signatures":[{"keyid":"k","sig":"AAAA"}],"extra":[1,}}`
	if _, err := dsse.EnvelopeOfBundle([]byte(badSig)); codeOf(err) != dsse.CodeMalformedEnvelope {
		t.Errorf("got %v, want malformed-envelope", err)
	}
}

type chainCase struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Current struct {
		Keys []struct {
			KeyID     string `json:"key_id"`
			PublicKey string `json:"public_key"`
		} `json:"keys"`
	} `json:"current"`
	Bundle string `json:"bundle"`
}

func policyKeys(t *testing.T, c chainCase) *dsse.KeySet {
	t.Helper()
	var keys []dsse.Key
	for _, k := range c.Current.Keys {
		der, err := base64.StdEncoding.DecodeString(k.PublicKey)
		if err != nil {
			t.Fatal(err)
		}
		public, err := x509.ParsePKIXPublicKey(der)
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, dsse.Key{ID: k.KeyID, Scheme: dsse.SchemeECDSAP256SHA256, Public: public})
	}
	ks, err := dsse.NewKeySet(keys...)
	if err != nil {
		t.Fatal(err)
	}
	return ks
}

// TestBundlesOfTheTypeScriptChainKitVerify proves Go reads and verifies every bundle the TypeScript kit wrote.
//
// @obligation AC-34
func TestBundlesOfTheTypeScriptChainKitVerify(t *testing.T) {
	raw, err := os.ReadFile("../../../packages/contract/conformance/c10-chain/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var kit struct {
		PayloadTypes map[string]string `json:"payload_types"`
		Cases        []chainCase       `json:"cases"`
	}
	if err := json.Unmarshal(raw, &kit); err != nil {
		t.Fatal(err)
	}
	two := 0
	for _, c := range kit.Cases {
		two += kitBundleVerdict(t, c, kit.PayloadTypes)
	}
	if two < 4 {
		t.Errorf("the kit holds %d co-signed bundles, want the four of the chain kit", two)
	}
}

// kitBundleVerdict verifies one kit bundle under the current policy's keys and returns its co-signed pairs.
// Only the cases signed by a key outside the current policy may answer wrong-key.
func kitBundleVerdict(t *testing.T, c chainCase, types map[string]string) int {
	t.Helper()
	kind := c.Kind
	if kind == "break-glass" {
		kind = "policy"
	}
	env, err := dsse.EnvelopeOfBundle([]byte(c.Bundle))
	if err != nil {
		t.Fatalf("%s: %v", c.Name, err)
	}
	_, ids, err := dsse.VerifyBundle([]byte(c.Bundle), policyKeys(t, c), types[kind])
	outside := c.Name == "outside-key" || c.Name == "release-outside-policy" || strings.HasPrefix(c.Name, "break-glass")
	switch {
	case err == nil && len(ids) == len(env.Signatures):
		return len(ids) / 2
	case outside && codeOf(err) == dsse.CodeWrongKey:
		return 0
	}
	t.Errorf("%s: got %v from %v", c.Name, ids, err)
	return 0
}
