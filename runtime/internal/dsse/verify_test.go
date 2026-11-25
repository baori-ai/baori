package dsse_test

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

func newP256(t *testing.T, id string) (dsse.Signer, dsse.Key) {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generating P-256: %v", err)
	}
	return mustSigner(t, id, dsse.SchemeECDSAP256SHA256, private),
		dsse.Key{ID: id, Scheme: dsse.SchemeECDSAP256SHA256, Public: &private.PublicKey}
}

func mustSigner(t *testing.T, id string, scheme dsse.Scheme, key any) dsse.Signer {
	t.Helper()
	private, ok := key.(crypto.Signer)
	if !ok {
		t.Fatalf("key %q cannot sign", id)
	}
	signer, err := dsse.NewSigner(id, scheme, private)
	if err != nil {
		t.Fatalf("building signer %q: %v", id, err)
	}
	return signer
}

func publicOf(t *testing.T, key any) crypto.PublicKey {
	t.Helper()
	private, ok := key.(crypto.Signer)
	if !ok {
		t.Fatalf("not a private key")
	}
	return private.Public()
}

func sign(t *testing.T, s dsse.Signer, pt dsse.PayloadType, payload string) []byte {
	t.Helper()
	raw, err := s.Sign(pt, []byte(payload))
	if err != nil {
		t.Fatalf("signing: %v", err)
	}
	return raw
}

func mustVerify(t *testing.T, ks *dsse.KeySet, raw []byte, pt dsse.PayloadType) []byte {
	t.Helper()
	payload, err := dsse.NewVerifier(ks).Verify(raw, pt)
	if err != nil {
		t.Fatalf("got %v, want the envelope verified", err)
	}
	return payload
}

func refusedWith(t *testing.T, ks *dsse.KeySet, raw []byte, pt dsse.PayloadType, want dsse.Code) {
	t.Helper()
	payload, err := dsse.NewVerifier(ks).Verify(raw, pt)
	if code := refusalCode(t, err); code != want || payload != nil {
		t.Errorf("got %q and %d payload bytes, want %q and none", code, len(payload), want)
	}
}

// toP1363 rewrites an ASN.1 DER ECDSA signature as 64 bytes of r and s.
func toP1363(t *testing.T, raw []byte) []byte {
	t.Helper()
	var env dsse.Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("reading the envelope: %v", err)
	}
	der, _ := base64.StdEncoding.DecodeString(env.Signatures[0].Sig)
	var rs struct{ R, S *big.Int }
	if _, err := asn1.Unmarshal(der, &rs); err != nil {
		t.Fatalf("reading the DER signature: %v", err)
	}
	sig := make([]byte, 64)
	rs.R.FillBytes(sig[:32])
	rs.S.FillBytes(sig[32:])
	env.Signatures[0].Sig = base64.StdEncoding.EncodeToString(sig)
	out, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("writing the envelope: %v", err)
	}
	return out
}

// @obligation AC-20
func TestP256Verifies(t *testing.T) {
	signer, key := newP256(t, "p256")
	ks := mustKeySet(t, key)
	raw := sign(t, signer, dsse.PayloadTypeC9DesiredState, `{"case":"go"}`)
	if got := mustVerify(t, ks, raw, dsse.PayloadTypeC9DesiredState); string(got) != `{"case":"go"}` {
		t.Errorf("AC-20 ASN.1: got %q", got)
	}
	if got := mustVerify(t, ks, toP1363(t, raw), dsse.PayloadTypeC9DesiredState); string(got) != `{"case":"go"}` {
		t.Errorf("AC-20 P1363: got %q", got)
	}
	runKitCases(t, "p256-asn1", "p256-p1363")
	kitSigner := mustSigner(t, "p256-trusted", dsse.SchemeECDSAP256SHA256, kitPrivate(t, "p256-trusted"))
	trusted, err := kitEntry(t, readKit(t), "p256-trusted")
	if err != nil {
		t.Fatalf("reading the kit key: %v", err)
	}
	mustVerify(t, mustKeySet(t, trusted), sign(t, kitSigner, dsse.PayloadTypeRelease, `{}`), dsse.PayloadTypeRelease)
}

// @obligation AC-21
func TestRSA2048Verifies(t *testing.T) {
	k := readKit(t)
	for _, name := range []string{"rsa2048-pkcs1", "rsa2048-pss"} {
		key, err := kitEntry(t, k, name)
		if err != nil {
			t.Fatalf("AC-21 %s: %v", name, err)
		}
		signer := mustSigner(t, key.ID, key.Scheme, kitPrivate(t, name))
		raw := sign(t, signer, dsse.PayloadTypeReceipt, `{"scheme":"`+string(key.Scheme)+`"}`)
		mustVerify(t, mustKeySet(t, key), raw, dsse.PayloadTypeReceipt)
	}
	runKitCases(t, "rsa2048-pkcs1", "rsa2048-pss")
}

// @obligation AC-30
func TestTheKeyEntryPinsTheScheme(t *testing.T) {
	private := kitPrivate(t, "rsa2048-pkcs1")
	public := publicOf(t, private)
	pss := mustSigner(t, "rsa", dsse.SchemeRSAPSSSHA256, private)
	pkcs1 := mustSigner(t, "rsa", dsse.SchemeRSAPKCS1v15SHA256, private)
	asPKCS1 := mustKeySet(t, dsse.Key{ID: "rsa", Scheme: dsse.SchemeRSAPKCS1v15SHA256, Public: public})
	asPSS := mustKeySet(t, dsse.Key{ID: "rsa", Scheme: dsse.SchemeRSAPSSSHA256, Public: public})
	refusedWith(t, asPKCS1, sign(t, pss, dsse.PayloadTypeReceipt, `{}`), dsse.PayloadTypeReceipt, dsse.CodeChangedBytes)
	refusedWith(t, asPSS, sign(t, pkcs1, dsse.PayloadTypeReceipt, `{}`), dsse.PayloadTypeReceipt, dsse.CodeChangedBytes)
	raw := sign(t, pss, dsse.PayloadTypeReceipt, `{}`)
	extra := []byte(`"alg":"PS256","scheme":"rsa-pss-sha256","signatures"`)
	withAlg := bytes.Replace(raw, []byte(`"signatures"`), extra, 1)
	refusedWith(t, asPKCS1, withAlg, dsse.PayloadTypeReceipt, dsse.CodeChangedBytes)
	runKitCases(t, "scheme-pinned-pkcs1-given-pss", "scheme-pinned-pss-given-pkcs1")
}

// @obligation AC-23
func TestAC23AKeyOutsideTheSetIsWrongKey(t *testing.T) {
	signer, _ := newP256(t, "outside")
	_, trusted := newP256(t, "trusted")
	raw := sign(t, signer, dsse.PayloadTypeC9DesiredState, `{}`)
	refusedWith(t, mustKeySet(t, trusted), raw, dsse.PayloadTypeC9DesiredState, dsse.CodeWrongKey)
	refusedWith(t, nil, raw, dsse.PayloadTypeC9DesiredState, dsse.CodeWrongKey)
	runKitCases(t, "wrong-key", "wrong-key-empty-set")
}

// @obligation AC-24
func TestAC24OneChangedPayloadByteIsChangedBytes(t *testing.T) {
	signer, key := newP256(t, "k")
	payload := []byte(`{"amount":100}`)
	raw := sign(t, signer, dsse.PayloadTypeRelease, string(payload))
	flipped := bytes.Clone(payload)
	flipped[len(flipped)-2] ^= 1
	changed := bytes.Replace(raw, []byte(base64.StdEncoding.EncodeToString(payload)),
		[]byte(base64.StdEncoding.EncodeToString(flipped)), 1)
	refusedWith(t, mustKeySet(t, key), changed, dsse.PayloadTypeRelease, dsse.CodeChangedBytes)
	runKitCases(t, "changed-bytes")
}

// @obligation AC-25
func TestAC25WrongPayloadTypeIsCheckedBeforeTheParse(t *testing.T) {
	signer, key := newP256(t, "k")
	raw := sign(t, signer, dsse.PayloadTypeReceipt, "not json {")
	refusedWith(t, mustKeySet(t, key), raw, dsse.PayloadTypeC9DesiredState, dsse.CodeWrongPayloadType)
	runKitCases(t, "wrong-payload-type")
}

func TestASignedPayloadThatIsNotJSONIsMalformed(t *testing.T) {
	signer, key := newP256(t, "k")
	raw := sign(t, signer, dsse.PayloadTypeReceipt, "not json {")
	refusedWith(t, mustKeySet(t, key), raw, dsse.PayloadTypeReceipt, dsse.CodeMalformedEnvelope)
}

func TestNewSignerRefusesAKeyThatDoesNotFit(t *testing.T) {
	small, ok := kitPrivate(t, "rsa2047").(crypto.Signer)
	if !ok {
		t.Fatal("the kit key rsa2047 cannot sign")
	}
	_, err := dsse.NewSigner("small", dsse.SchemeRSAPKCS1v15SHA256, small)
	if code := refusalCode(t, err); code != dsse.CodeUnsupportedKey {
		t.Errorf("RSA-2047 signer: got %q, want unsupported-key", code)
	}
	if _, err := dsse.NewSigner("none", dsse.SchemeECDSAP256SHA256, nil); err == nil {
		t.Errorf("a nil key: got a signer, want unsupported-key")
	}
	signer, _ := newP256(t, "k")
	if signer.KeyID() != "k" {
		t.Errorf("KeyID: got %q", signer.KeyID())
	}
	if _, err := signer.Sign("", []byte("{}")); err == nil {
		t.Errorf("an empty payload type: got an envelope, want an error")
	}
}

// @obligation AC-35
func TestRefusalAuditLine(t *testing.T) {
	const canary = "CANARY-7f3e"
	signer, _ := newP256(t, "key-"+canary)
	_, trusted := newP256(t, "trusted")
	raw := sign(t, signer, dsse.PayloadTypeC9DesiredState, `{"secret":"`+canary+`"}`)
	_, err := dsse.NewVerifier(mustKeySet(t, trusted)).Verify(raw, dsse.PayloadTypeC9DesiredState)
	refusal := dsse.Refuse(refusalCode(t, err))
	for code := range allCodes() {
		if text := dsse.Refuse(code).Error(); strings.Contains(text, canary) || strings.ContainsAny(text, "\\{}") ||
			strings.Contains(text, "/Users") || strings.Contains(text, "BEGIN") {
			t.Errorf("AC-35 %s: the sentence %q leaks a value, a path or key material", code, text)
		}
	}
	at := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	line := dsse.AuditLine(refusal, string(dsse.PayloadTypeC9DesiredState), "key-"+canary+"\n{x}", at)
	var audit dsse.Audit
	if err := json.Unmarshal([]byte(line), &audit); err != nil {
		t.Fatalf("AC-35 reading the audit line %q: %v", line, err)
	}
	want := dsse.Audit{
		Code: dsse.CodeWrongKey, DocumentType: string(dsse.PayloadTypeC9DesiredState),
		KeyID: "key-" + canary + "x", At: "2026-11-25T12:00:00Z",
	}
	if audit != want || strings.Contains(line, "secret") {
		t.Errorf("AC-35 audit line:\n got  %+v\n want %+v", audit, want)
	}
}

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

// TestS6Signature verifies one platform signature the owner uploaded, when the signing-s6 workflow names it in
// S6_ENVELOPE and S6_KEY; it is skipped otherwise.
func TestS6Signature(t *testing.T) {
	envelopePath, keyPath := os.Getenv("S6_ENVELOPE"), os.Getenv("S6_KEY")
	if envelopePath == "" || keyPath == "" {
		t.Skip("set S6_ENVELOPE and S6_KEY to verify an uploaded platform signature")
	}
	raw, err := os.ReadFile(envelopePath) //nolint:gosec // the path is the workflow's own input
	if err != nil {
		t.Fatalf("reading the S6 envelope: %v", err)
	}
	keyJSON, err := os.ReadFile(keyPath) //nolint:gosec // the path is the workflow's own input
	if err != nil {
		t.Fatalf("reading the S6 key entry: %v", err)
	}
	var entry kitKey
	if err := json.Unmarshal(keyJSON, &entry); err != nil {
		t.Fatalf("reading the S6 key entry: %v", err)
	}
	key, err := dsse.KeyFromPEM(entry.KeyID, dsse.Scheme(entry.Scheme), []byte(entry.PublicKey))
	if err != nil {
		t.Fatalf("the S6 key entry: %v", err)
	}
	mustVerify(t, mustKeySet(t, key), raw, dsse.PayloadType(os.Getenv("S6_PAYLOAD_TYPE")))
}
