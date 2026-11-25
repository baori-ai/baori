package dsse_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

func TestPAEMatchesTheDSSEVector(t *testing.T) {
	got := dsse.PAE("http://example.com/HelloWorld", []byte("hello world"))
	want := "DSSEv1 29 http://example.com/HelloWorld 11 hello world"
	if string(got) != want {
		t.Errorf("PAE:\n got  %q\n want %q", got, want)
	}
	if got := dsse.PAE("t", nil); string(got) != "DSSEv1 1 t 0 " {
		t.Errorf("PAE of an empty payload: got %q", got)
	}
}

func TestPAECountsBytesNotRunes(t *testing.T) {
	got := dsse.PAE("é", []byte("ü"))
	if want := []byte("DSSEv1 2 é 2 ü"); !bytes.Equal(got, want) {
		t.Errorf("PAE: got %q, want %q", got, want)
	}
}

func TestStrictBase64(t *testing.T) {
	cases := map[string]bool{"e30=": true, "": true, "e30": false, "e30*": false, "e3\n0=": false, "e30=\r": false}
	for in, ok := range cases {
		if _, got := dsse.StrictBase64(in); got != ok {
			t.Errorf("StrictBase64(%q): got %v, want %v", in, got, ok)
		}
	}
}

func refusalCode(t *testing.T, err error) dsse.Code {
	t.Helper()
	var refusal *dsse.Refusal
	if !errors.As(err, &refusal) {
		t.Fatalf("got %v, want a *dsse.Refusal", err)
	}
	return refusal.Code
}

func envelopeJSON(payloadType, payload, sigs string) []byte {
	return []byte(`{"payloadType":"` + payloadType + `","payload":"` + payload + `","signatures":` + sigs + `}`)
}

// @obligation AC-31
func TestAC31MalformedAndJWSAreRefusedByName(t *testing.T) {
	pt := string(dsse.PayloadTypeC9DesiredState)
	sig := `[{"keyid":"k","sig":"AAAA"}]`
	malformed := map[string][]byte{
		"not JSON":          []byte("not an envelope"),
		"no payloadType":    []byte(`{"payload":"e30=","signatures":[{"keyid":"k","sig":"AAAA"}]}`),
		"payloadType null":  []byte(`{"payloadType":null,"payload":"e30=","signatures":[{"keyid":"k","sig":"AAAA"}]}`),
		"bad base64":        envelopeJSON(pt, "e30*", sig),
		"zero signatures":   envelopeJSON(pt, "e30=", "[]"),
		"nine signatures":   envelopeJSON(pt, "e30=", "["+repeat(`{"keyid":"k","sig":"AAAA"}`, 9)+"]"),
		"empty sig":         envelopeJSON(pt, "e30=", `[{"keyid":"k","sig":""}]`),
		"numeric keyid":     envelopeJSON(pt, "e30=", `[{"keyid":7,"sig":"AAAA"}]`),
		"field name case":   []byte(`{"PayloadType":"` + pt + `","payload":"e30=","signatures":` + sig + `}`),
		"array":             []byte(`[1,2]`),
		"invalid UTF-8":     append([]byte(`{"payloadType":"`), 0xff, '"', '}'),
		"signature is null": envelopeJSON(pt, "e30=", `[null]`),
	}
	verifier := dsse.NewVerifier(nil)
	for name, raw := range malformed {
		payload, err := verifier.Verify(raw, dsse.PayloadTypeC9DesiredState)
		if code := refusalCode(t, err); code != dsse.CodeMalformedEnvelope || payload != nil {
			t.Errorf("%s: got %q and %d bytes, want malformed-envelope and no bytes", name, code, len(payload))
		}
	}
	jws := strings.Join([]string{"eyJhbGciOiJFUzI1NiJ9", "eyJraXQiOiJiYW9yaSJ9", "c2lnbmF0dXJl\n"}, ".")
	if code := refusalCode(t, verifyErr(verifier, []byte(jws))); code != dsse.CodeJWSRefused {
		t.Errorf("compact JWS: got %q, want jws-refused", code)
	}
}

func verifyErr(v dsse.Verifier, raw []byte) error {
	_, err := v.Verify(raw, dsse.PayloadTypeC9DesiredState)
	return err
}

func repeat(one string, n int) string {
	out := one
	for range n - 1 {
		out += "," + one
	}
	return out
}

func TestIsCompactJWS(t *testing.T) {
	cases := map[string]bool{
		"a.b.c": true, "a.b.\n": true, "a..": true, ".b.c": false, "a.b": false, "a.b.c.d": false, "a.b=.c": false,
		`{"a":"b.c.d"}`: false,
	}
	for in, want := range cases {
		if got := dsse.IsCompactJWS(in); got != want {
			t.Errorf("IsCompactJWS(%q): got %v, want %v", in, got, want)
		}
	}
}

func TestEnvelopeRoundTripsTheExactBytes(t *testing.T) {
	payload := []byte("{\"b\": 1,\n \"a\":2}")
	signer, key := newP256(t, "k")
	raw, err := signer.Sign(dsse.PayloadTypeRelease, payload)
	if err != nil {
		t.Fatalf("signing: %v", err)
	}
	ks := mustKeySet(t, key)
	got, err := dsse.NewVerifier(ks).Verify(raw, dsse.PayloadTypeRelease)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("got %q, %v; want the exact payload bytes", got, err)
	}
	if want := base64.StdEncoding.EncodeToString(payload); !bytes.Contains(raw, []byte(want)) {
		t.Errorf("the envelope does not carry the standard base64 of the exact payload")
	}
}
