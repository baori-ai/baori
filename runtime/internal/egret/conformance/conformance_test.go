package conformance_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/conformance"
)

const contractDir = "../../../../packages/contract"

const egretDir = "egret"

// protocolNames are the C9 schemas whose Go types the runtime holds.
func protocolNames() []string {
	return []string{
		"desired-state", "permission-snapshot", "sync-call", "sync-reply", "observed-state", "calls-list",
		"key-rotation", "trusted-root", "identity-statement", "confirmation",
	}
}

func contractFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS(contractDir), name)
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	return data
}

func desiredSchema(t *testing.T) []byte {
	t.Helper()
	return contractFile(t, "schema/protocol/desired-state.json")
}

// commonSchema is common.json without its x-reader-pattern annotations, which name what a reader accepts and which
// the runtime schema checker does not read yet; the writer patterns they sit beside stay.
func commonSchema(t *testing.T) []byte {
	t.Helper()
	var doc any
	if err := json.Unmarshal(contractFile(t, "schema/common.json"), &doc); err != nil {
		t.Fatal(err)
	}
	stripped, err := json.Marshal(withoutReaderPatterns(doc))
	if err != nil {
		t.Fatal(err)
	}
	return stripped
}

func withoutReaderPatterns(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		delete(typed, "x-reader-pattern")
		for key, inner := range typed {
			typed[key] = withoutReaderPatterns(inner)
		}
	case []any:
		for i, inner := range typed {
			typed[i] = withoutReaderPatterns(inner)
		}
	}
	return value
}

// AC-54: the C9 conformance kit kit.json on DSSE gives every case its expected verdict, code and class in the Go
// runner, as in the TS runner: the accept, signature, document, action and replay cases plus a wrong payload type and
// a refused JWS.
//
// @obligation AC-49 AC-54
func TestKitVerdicts(t *testing.T) {
	runner, kit, err := conformance.NewRunner(contractFile(t, "conformance/kit.json"), desiredSchema(t), commonSchema(t))
	if err != nil {
		t.Fatalf("got %v, want the kit read", err)
	}
	codes := map[string]bool{}
	for _, one := range kit.Cases {
		t.Run(one.Name, func(t *testing.T) {
			got := runner.Check(one.Raw())
			want := conformance.Verdict{Verdict: one.Verdict, Code: one.Code, Class: one.Class}
			if got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
		codes[one.Code] = true
	}
	for _, code := range []string{
		"", "wrong-key", "changed-bytes", "wrong-payload-type", "jws-refused", "document-shape", "action-off-list",
		"document-window", "document-older", "document-replay",
	} {
		if !codes[code] {
			t.Errorf("the kit has no case for %q", code)
		}
	}
}

type signed struct {
	key *ecdsa.PrivateKey
	kit []byte
}

func newSigned(t *testing.T) signed {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(key.Public())
	if err != nil {
		t.Fatal(err)
	}
	kit := map[string]any{
		"contract_version": "1", "now": "2026-11-25T15:00:00Z", "last_sequence": 5,
		"payload_type": string(dsse.PayloadTypeC9DesiredState), "seen_nonces": []string{"SeenNonceSeenNonce000a"},
		"keys": []map[string]string{{
			"keyid": "k", "scheme": string(dsse.SchemeECDSAP256SHA256),
			"public_key": string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})),
		}},
	}
	data, _ := json.Marshal(kit)
	return signed{key: key, kit: data}
}

func signWith(t *testing.T, key *ecdsa.PrivateKey, kid string, pt dsse.PayloadType, claims any) string {
	t.Helper()
	signer, err := dsse.NewSigner(kid, dsse.SchemeECDSAP256SHA256, key)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := signer.Sign(pt, payload)
	if err != nil {
		t.Fatal(err)
	}
	return string(envelope)
}

func (s signed) envelope(t *testing.T, claims any) string {
	t.Helper()
	return signWith(t, s.key, "k", dsse.PayloadTypeC9DesiredState, claims)
}

func samplePayload(t *testing.T) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(contractFile(t, "conformance/samples/desired-state.json"), &payload); err != nil {
		t.Fatal(err)
	}
	payload["issued_at"], payload["expires_at"], payload["sequence"] = "2026-11-25T14:59:00Z", "2026-11-25T15:30:00Z", 6
	return payload
}

func with(payload map[string]any, key string, value any) map[string]any {
	out := map[string]any{}
	for k, v := range payload {
		out[k] = v
	}
	if value == nil {
		delete(out, key)
	} else {
		out[key] = value
	}
	return out
}

// @obligation AC-49 AC-54
func TestRunnerRefusalClasses(t *testing.T) {
	s := newSigned(t)
	runner, _, err := conformance.NewRunner(s.kit, desiredSchema(t), commonSchema(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range refusalCases(t, s, samplePayload(t)) {
		t.Run(c.name, func(t *testing.T) {
			if got := runner.Check(c.raw); got != c.want {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestNewRunnerRefusesAnUnreadableKit(t *testing.T) {
	good := newSigned(t).kit
	badKey := strings.Replace(string(good), `"scheme":"ecdsa-p256-sha256"`, `"scheme":"rsa-pss-sha256"`, 1)
	twice := strings.Replace(string(good), `"keys":[`, `"keys":[{"keyid":"k","scheme":"ecdsa-p256-sha256",`+
		`"public_key":"x"},`, 1)
	badNow := strings.Replace(string(good), `"now":"2026-11-25T15:00:00Z"`, `"now":"soon"`, 1)
	cases := []struct {
		name         string
		kit, desired []byte
	}{
		{"kit not json", []byte("{"), desiredSchema(t)},
		{"keys not a list", []byte(`{"keys":7}`), desiredSchema(t)},
		{"no keys", []byte(`{"keys":[],"payload_type":"x"}`), desiredSchema(t)},
		{"a key that does not fit its scheme", []byte(badKey), desiredSchema(t)},
		{"an unreadable key", []byte(twice), desiredSchema(t)},
		{"an unreadable clock", []byte(badNow), desiredSchema(t)},
		{"schema unreadable", good, []byte(`{"type":"object","contains":{}}`)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, _, err := conformance.NewRunner(c.kit, c.desired, commonSchema(t)); !errors.Is(err,
				conformance.ErrKit) {
				t.Errorf("got %v, want ErrKit", err)
			}
		})
	}
}
