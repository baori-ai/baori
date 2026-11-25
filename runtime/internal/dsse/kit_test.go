package dsse_test

import (
	"crypto"
	"encoding/base64"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

func allCodes() map[dsse.Code]bool {
	return map[dsse.Code]bool{
		dsse.CodeWrongKey: true, dsse.CodeChangedBytes: true, dsse.CodeWrongPayloadType: true,
		dsse.CodeTrustedRootExpired: true, dsse.CodeTrustedRootOlder: true, dsse.CodeIdentityNameOnly: true,
		dsse.CodeIdentityMismatch: true, dsse.CodeUnsupportedKey: true, dsse.CodeMalformedEnvelope: true,
		dsse.CodeJWSRefused: true,
	}
}

// runKitCases runs the named envelope cases of the shared signing kit, or every envelope case when none is named.
func runKitCases(t *testing.T, names ...string) int {
	t.Helper()
	k := readKit(t)
	ran := 0
	for _, c := range k.Cases {
		if c.Kind != "envelope" || len(names) > 0 && !slices.Contains(names, c.Name) {
			continue
		}
		ran++
		if got := kitVerdict(t, k, c); got != c.Code {
			t.Errorf("kit case %s (%s): Go gives %q, the kit expects %q", c.Name, c.Criteria, got, c.Code)
		}
	}
	if len(names) > 0 && ran != len(names) {
		t.Errorf("the signing kit holds %d of the envelope cases %q", ran, names)
	}
	return ran
}

// kitVerdict verifies one envelope case and returns its refusal code, or "" when it verifies.
func kitVerdict(t *testing.T, k kit, c kitCase) string {
	t.Helper()
	keys := make([]dsse.Key, 0, len(c.Keys))
	for _, name := range c.Keys {
		key, err := kitEntry(t, k, name)
		if err != nil {
			return string(refusalCode(t, err))
		}
		keys = append(keys, key)
	}
	ks, err := dsse.NewKeySet(keys...)
	if err != nil {
		return string(refusalCode(t, err))
	}
	input := strings.Join(c.InputParts, ".")
	if c.Input != nil {
		input = *c.Input
	}
	payload, err := dsse.NewVerifier(ks).Verify([]byte(input), dsse.PayloadType(c.PayloadType))
	if err != nil {
		if payload != nil {
			t.Errorf("kit case %s: a refusal returned payload bytes", c.Name)
		}
		return string(refusalCode(t, err))
	}
	return ""
}

// @obligation AC-33
func TestTSKitVerifiesInGo(t *testing.T) {
	if ran := runKitCases(t); ran == 0 {
		t.Fatal("AC-33: the signing kit holds no envelope case")
	}
}

// @obligation AC-32
func TestEveryCodeHasAKitCase(t *testing.T) {
	covered := map[string]bool{}
	for _, c := range readKit(t).Cases {
		if (c.Verdict == "refuse") != (c.Code != "") {
			t.Errorf("AC-32 kit case %s: verdict %q with code %q", c.Name, c.Verdict, c.Code)
		}
		covered[c.Code] = true
	}
	for _, code := range commonEnum(t, "signatureRefusal") {
		if !covered[code] {
			t.Errorf("AC-32: refusal code %q has no case in the signing kit; add one", code)
		}
	}
}

// goSignedCase is one envelope Go signs for the TypeScript side to verify: the payload type the verifier expects,
// the exact input, the kit keys the verifier trusts and the refusal code Go gives, empty when it verifies.
type goSignedCase struct {
	Name        string   `json:"name"`
	PayloadType string   `json:"payload_type"`
	Input       string   `json:"input"`
	Keys        []kitKey `json:"keys"`
	Code        string   `json:"code"`
}

// goSignedCases signs the envelopes TypeScript verifies, with the kit's committed test keys: a good envelope under
// each scheme, then one changed byte, a key outside the set, another payload type, a compact JWS and a broken shape.
func goSignedCases(t *testing.T) []goSignedCase {
	t.Helper()
	k := readKit(t)
	payload := `{"environment":"env-1","sequence":1}`
	desired, release := dsse.PayloadTypeC9DesiredState, dsse.PayloadTypeRelease
	signed := func(name string, scheme dsse.Scheme, pt dsse.PayloadType) string {
		signer := mustSigner(t, k.Keys[name].KeyID, scheme, kitPrivate(t, name).(crypto.Signer))
		return string(sign(t, signer, pt, payload))
	}
	good := signed("p256-trusted", dsse.SchemeECDSAP256SHA256, desired)
	tampered := oneByteChanged(t, good)
	trusted := []kitKey{k.Keys["p256-trusted"]}
	return []goSignedCase{
		{"p256", string(desired), good, trusted, ""},
		{
			"rsa-pkcs1", string(release), signed("rsa2048-pkcs1", dsse.SchemeRSAPKCS1v15SHA256, release),
			[]kitKey{k.Keys["rsa2048-pkcs1"]},
			"",
		},
		{
			"rsa-pss", string(release), signed("rsa2048-pss", dsse.SchemeRSAPSSSHA256, release),
			[]kitKey{k.Keys["rsa2048-pss"]},
			"",
		},
		{"changed-bytes", string(desired), tampered, trusted, string(dsse.CodeChangedBytes)},
		{
			"wrong-key", string(desired), signed("p256-outside", dsse.SchemeECDSAP256SHA256, desired), trusted,
			string(dsse.CodeWrongKey),
		},
		{"wrong-payload-type", string(release), good, trusted, string(dsse.CodeWrongPayloadType)},
		{
			"jws-refused", string(desired), "eyJhbGciOiJFUzI1NiJ9.eyJzZXF1ZW5jZSI6MX0.c2ln", trusted,
			string(dsse.CodeJWSRefused),
		},
		{"malformed-envelope", string(desired), `{"payloadType":1}`, trusted, string(dsse.CodeMalformedEnvelope)},
	}
}

// oneByteChanged is the envelope with one byte of its payload changed and the signature kept.
func oneByteChanged(t *testing.T, raw string) string {
	t.Helper()
	var envelope map[string]any
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		t.Fatal(err)
	}
	payload, _ := base64.StdEncoding.DecodeString(envelope["payload"].(string))
	payload[1] ^= 1
	envelope["payload"] = base64.StdEncoding.EncodeToString(payload)
	out, _ := json.Marshal(envelope)
	return string(out)
}

// @obligation AC-33
// TestGoSignsForTypeScript verifies in Go every envelope Go signs for the TypeScript side and, when
// DSSE_GO_SIGNED_OUT names a file, writes them there so test/cross-language-signing.test.ts verifies the same bytes
// and expects the same codes.
func TestGoSignsForTypeScript(t *testing.T) {
	cases := goSignedCases(t)
	for _, c := range cases {
		keys := make([]dsse.Key, 0, len(c.Keys))
		for _, entry := range c.Keys {
			key, err := dsse.KeyFromPEM(entry.KeyID, dsse.Scheme(entry.Scheme), []byte(entry.PublicKey))
			if err != nil {
				t.Fatalf("%s: %v", c.Name, err)
			}
			keys = append(keys, key)
		}
		got := ""
		if _, err := dsse.NewVerifier(mustKeySet(t, keys...)).Verify([]byte(c.Input),
			dsse.PayloadType(c.PayloadType)); err != nil {
			got = string(refusalCode(t, err))
		}
		if got != c.Code {
			t.Errorf("%s: Go gives %q, want %q", c.Name, got, c.Code)
		}
	}
	out := os.Getenv("DSSE_GO_SIGNED_OUT")
	if out == "" {
		return
	}
	data, err := json.Marshal(cases)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, data, 0o600); err != nil { //nolint:gosec // the path is the test run's own setting
		t.Fatalf("writing the Go-signed envelopes: %v", err)
	}
}
