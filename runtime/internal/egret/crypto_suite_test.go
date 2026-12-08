package egret_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/transit"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/erase"
)

// vectorKeys resolves a key id to exactly one key record, as the peer list and key store do.
type vectorKeys map[cryptojob.KeyID]cryptojob.PublicKey

func (k vectorKeys) ByID(id cryptojob.KeyID) (cryptojob.PublicKey, bool) {
	key, ok := k[id]
	return key, ok
}

// shipped is the suite version of the shipped crypto-suite.json.
const shipped = "2026.12"

// expect fails the test with the message when ok is false.
func expect(t *testing.T, ok bool, format string, args ...any) {
	t.Helper()
	if !ok {
		t.Fatalf(format, args...)
	}
}

// refuses fails the test when err is nil.
func refuses(t *testing.T, err error, what string) {
	t.Helper()
	expect(t, err != nil, "%s was accepted", what)
}

// is fails the test when err is not target under errors.Is.
func is(t *testing.T, err, target error, what string) {
	t.Helper()
	expect(t, errors.Is(err, target), "got %v for %s, want %v", err, what, target)
}

func noErr(t *testing.T, err error) {
	t.Helper()
	expect(t, err == nil, "unexpected error: %v", err)
}

func conformance(t *testing.T, name string, into any) {
	t.Helper()
	path := filepath.Join("..", "..", "..", "packages", "contract", "conformance", name, "cases.json")
	raw, err := os.ReadFile(path) //nolint:gosec // the shared vectors in this repository, a fixed folder
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatalf("reading the %s vectors: %v", name, err)
	}
}

func ecdsaKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// signedText rebuilds the signed bytes of FR-51 from a signature's fields.
func signedText(s egret.Signature) string {
	return strings.Join([]string{
		s.Method, s.Path, s.BodyHash, strconv.FormatInt(s.Issued, 10), s.Nonce, "suite:" + s.Suite, "kid:" + s.KeyID,
	}, "\n")
}

// @obligation AC-25
// TestAC25ARequestSignatureIsOneECDSALockNamingItsKeyAndSuite proves a request signed by a Baori server carries one
// ECDSA P-256 signature, names its key id and carries the suite inside the signed bytes, and that the Baori-Suite
// header is for people only: the verifier reads the suite from the signature.
func TestAC25ARequestSignatureIsOneECDSALockNamingItsKeyAndSuite(t *testing.T) {
	plain := ecdsaKey(t)
	key := cryptojob.FromECDSA(plain, "")
	now := time.Unix(1_796_688_000, 0)
	body := []byte(`{"run":"r-1"}`)
	sig, err := egret.SignRequest(key, egret.Suite(), "POST", "/v1/egret/sync", body, now, "n-1")
	noErr(t, err)
	expect(t, sig.KeyID == string(key.ID()), "got kid %q, want the key's id", sig.KeyID)
	expect(t, strings.HasPrefix(sig.KeyID, "k1:"), "got kid %q, want the FR-43 id", sig.KeyID)
	expect(t, sig.Suite == shipped, "got suite %q, want the shipped suite", sig.Suite)
	raw, err := base64.StdEncoding.DecodeString(sig.Value)
	noErr(t, err)
	digest := sha256.Sum256([]byte(signedText(sig)))
	expect(t, ecdsa.VerifyASN1(&plain.PublicKey, digest[:], raw),
		"the value is not one ECDSA P-256 SHA-256 signature over the signed text")
	header := http.Header{}
	noErr(t, sig.SetHeaders(header))
	expect(t, header.Get(egret.HeaderSuite) == shipped, "got headers %v, want the suite beside the signature", header)
	expect(t, strings.Count(header.Get(egret.HeaderSignature), `"value"`) == 1, "got %v, want one signature", header)
	header.Set(egret.HeaderSuite, "2099.01")
	read, ok := egret.SignatureOf(header)
	expect(t, ok && read == sig, "got %+v, want the signature read back whole, Baori-Suite ignored", read)
	agreed, err := egret.VerifyRequest(vectorKeys{key.ID(): key.Public()}, read, body, now, egret.NewNonceGuard().Seen)
	noErr(t, err)
	expect(t, agreed.String() == shipped, "got %v, want the request verified at %s", agreed, shipped)
	_, err = egret.SignRequest(nil, egret.Suite(), "POST", "/p", body, now, "n")
	refuses(t, err, "a request signed with no key")
	_, err = egret.VerifyRequest(nil, sig, body, now, nil)
	is(t, err, egret.ErrRefused, "no keys")
	_, ok = egret.SignatureOf(http.Header{})
	expect(t, !ok, "a missing signature header read")
}

// @obligation AC-71
// TestAC71TheSuiteIsInsideTheSignedRequestAndTheEnrolmentProof proves changing the suite or the key id of a signed
// request in transit breaks its signature, and that the enrolment request carries the suite as the last line of the
// proof's input, so changing it breaks the proof.
func TestAC71TheSuiteIsInsideTheSignedRequestAndTheEnrolmentProof(t *testing.T) {
	key, other := cryptojob.FromECDSA(ecdsaKey(t), ""), cryptojob.FromECDSA(ecdsaKey(t), "")
	keys := vectorKeys{key.ID(): key.Public(), other.ID(): other.Public()}
	now := time.Unix(1_796_688_000, 0)
	body := []byte("x")
	sig, err := egret.SignRequest(key, egret.Suite(), "POST", "/p", body, now, "n-1")
	noErr(t, err)
	moved := sig
	moved.Suite = "2027.03"
	_, err = egret.VerifyRequest(keys, moved, body, now, nil)
	is(t, err, cryptojob.ErrBadSignature, "a suite changed in transit")
	is(t, err, egret.ErrRefused, "a suite changed in transit")
	swapped := sig
	swapped.KeyID = string(other.ID())
	_, err = egret.VerifyRequest(keys, swapped, body, now, nil)
	is(t, err, cryptojob.ErrBadSignature, "a key id changed in transit")
	bad := sig
	bad.Value = "not base64 %%%"
	_, err = egret.VerifyRequest(keys, bad, body, now, nil)
	is(t, err, egret.ErrRefused, "a bad signature encoding")
	enrolProofCarriesTheSuite(t)
}

// enrolProofCarriesTheSuite is the enrolment half of AC-71.
func enrolProofCarriesTheSuite(t *testing.T) {
	t.Helper()
	secret := []byte("enrolment proof secret, test only")
	enrol, err := egret.NewEnrolment("ENROL-1", ecdsaKey(t).Public())
	noErr(t, err)
	request, err := enrol.ProvedRequest(secret)
	noErr(t, err)
	expect(t, request.Suite == shipped, "got suite %q, want the shipped suite", request.Suite)
	noErr(t, request.Valid())
	der, _ := base64.StdEncoding.DecodeString(request.PublicKey)
	mac := hmac.New(sha256.New, secret)
	mac.Write(append(append(der, '\n'), request.Suite...))
	expect(t, request.Proof == base64.StdEncoding.EncodeToString(mac.Sum(nil)),
		"the proof is not HMAC-SHA256 over the public key DER, a newline and the suite")
	agreed, err := egret.VerifyEnrolProof(secret, request)
	noErr(t, err)
	expect(t, agreed.String() == shipped, "got %v, want the proof verified at %s", agreed, shipped)
	changed := request
	changed.Suite = "2027.03"
	_, err = egret.VerifyEnrolProof(secret, changed)
	is(t, err, egret.ErrRefused, "a suite changed in transit")
	expect(t, !errors.Is(err, cryptojob.ErrBelowFloor), "got %v, want the proof refused, not the floor", err)
	enrolProofRefuses(t, secret, request, der)
}

// enrolProofRefuses checks the refusals of the enrolment proof over a good request.
func enrolProofRefuses(t *testing.T, secret []byte, request egret.EnrolRequest, der []byte) {
	t.Helper()
	unread := request
	unread.PublicKey = notBase64
	_, err := egret.VerifyEnrolProof(secret, unread)
	is(t, err, egret.ErrRefused, "an unreadable key")
	_, err = egret.VerifyEnrolProof(nil, request)
	is(t, err, egret.ErrRefused, "no secret")
	_, err = egret.EnrolProof(nil, der, shipped)
	refuses(t, err, "a proof with no secret")
	unsuited := request
	unsuited.Suite = ""
	refuses(t, unsuited.Valid(), "an enrol request with no suite")
}

const notBase64 = "%%%"

type signedRequestKit struct {
	Keys []struct {
		Kid        string `json:"kid"`
		Alg        string `json:"alg"`
		Pub        string `json:"pub"`
		Generation string `json:"generation"`
	} `json:"keys"`
	Cases []struct {
		Name       string `json:"name"`
		Want       string `json:"want"`
		Reason     string `json:"reason"`
		Agreed     string `json:"agreed"`
		Now        int64  `json:"now"`
		Body       string `json:"body"`
		SignedText string `json:"signed_text"`
		Header     string `json:"header"`
	} `json:"cases"`
}

// @obligation AC-75
// TestAC75GoVerifiesTheSignedRequestVectors runs the shared signed-request vectors (the published input for the Egret
// service) through the Go egret package: every pass vector verifies with its agreed version, its header reads and
// writes back byte for byte and its signed text is the FR-51 text, and every refused vector is refused for its reason;
// a vector with no suite field is refused as below the floor.
func TestAC75GoVerifiesTheSignedRequestVectors(t *testing.T) {
	var kit signedRequestKit
	conformance(t, "signed-request", &kit)
	keys := vectorKeysOf(t, kit)
	expect(t, len(kit.Cases) > 0, "no signed-request vectors")
	for _, c := range kit.Cases {
		sig, ok := egret.SignatureOf(http.Header{egret.HeaderSignature: {c.Header}})
		expect(t, ok, "%s: the header does not read", c.Name)
		agreed, err := egret.VerifyRequest(keys, sig, []byte(c.Body), time.Unix(c.Now, 0), nil)
		if c.Want == "pass" {
			passVector(t, c.Name, sig, agreed.String(), err, c.Agreed, c.Header, c.SignedText)
			continue
		}
		refusedVector(t, c.Name, c.Reason, err)
		if c.Reason == "clock" {
			_, err := egret.VerifyRequest(keys, sig, []byte(c.Body), time.Unix(sig.Issued, 0), nil)
			expect(t, err == nil, "%s: got %v at its own time, want only the clock refused", c.Name, err)
		}
	}
}

func vectorKeysOf(t *testing.T, kit signedRequestKit) vectorKeys {
	t.Helper()
	keys := vectorKeys{}
	for _, k := range kit.Keys {
		der, err := base64.RawURLEncoding.DecodeString(k.Pub)
		noErr(t, err)
		record, err := cryptojob.ParsePublic(k.Alg, der, k.Generation)
		noErr(t, err)
		expect(t, string(record.ID) == k.Kid, "key %s: got id %s, want the FR-43 id", k.Kid, record.ID)
		keys[record.ID] = record
	}
	return keys
}

func passVector(t *testing.T, name string, sig egret.Signature, agreed string, err error, want, header, text string) {
	t.Helper()
	written, _ := json.Marshal(sig)
	expect(t, err == nil, "%s: got %v, want it verified", name, err)
	expect(t, agreed == want, "%s: got %s, want %s", name, agreed, want)
	expect(t, string(written) == header, "%s: the header does not write back byte for byte", name)
	expect(t, signedText(sig) == text, "%s: the signed text is not the FR-51 text", name)
}

func refusedVector(t *testing.T, name, reason string, err error) {
	t.Helper()
	want := reason
	if want == "body" || want == "clock" {
		want = "body-or-clock"
	}
	is(t, err, egret.ErrRefused, name)
	expect(t, reasonOf(err) == want, "%s: got %v (%s), want refused for %s", name, err, reasonOf(err), reason)
}

// reasonOf names the check a refusal came from, as the vectors do.
func reasonOf(err error) string {
	switch {
	case errors.Is(err, cryptojob.ErrBelowFloor):
		return "below-floor"
	case errors.Is(err, cryptojob.ErrKeyNotFound):
		return "unknown-key"
	case errors.Is(err, cryptojob.ErrBadSignature), errors.Is(err, cryptojob.ErrWrongKey):
		return "signature"
	case strings.Contains(err.Error(), "refused"):
		return "body-or-clock"
	}
	return ""
}

type enrolKit struct {
	Cases []enrolCase `json:"cases"`
}

type enrolCase struct {
	Name       string             `json:"name"`
	Want       string             `json:"want"`
	Reason     string             `json:"reason"`
	SecretText string             `json:"secret_text"`
	Request    egret.EnrolRequest `json:"request"`
	ProofInput string             `json:"proof_input"`
}

// @obligation AC-75
// TestAC75GoVerifiesTheEnrolVectors runs the shared enrolment vectors through the Go egret package: the pass vector's
// proof is remade byte for byte over the pinned input and verifies, a suite changed in transit or a wrong secret is
// refused on the proof, and a missing suite or one below the floor is refused as below the floor.
func TestAC75GoVerifiesTheEnrolVectors(t *testing.T) {
	var kit enrolKit
	conformance(t, filepath.Join("signing", "enrol"), &kit)
	expect(t, len(kit.Cases) > 0, "no enrolment vectors")
	for _, c := range kit.Cases {
		secret := []byte(c.SecretText)
		_, err := egret.VerifyEnrolProof(secret, c.Request)
		switch {
		case c.Want == "pass":
			passEnrol(t, c, secret, err)
		case c.Reason == "below-floor":
			is(t, err, cryptojob.ErrBelowFloor, c.Name)
			is(t, err, egret.ErrRefused, c.Name)
			_, agreeErr := c.Request.Agree()
			is(t, agreeErr, cryptojob.ErrBelowFloor, c.Name+" through Agree")
		default:
			is(t, err, egret.ErrRefused, c.Name)
			expect(t, !errors.Is(err, cryptojob.ErrBelowFloor), "%s: got %v, want the proof refused", c.Name, err)
		}
	}
}

func passEnrol(t *testing.T, c enrolCase, secret []byte, err error) {
	t.Helper()
	noErr(t, err)
	der, _ := base64.StdEncoding.DecodeString(c.Request.PublicKey)
	input := base64.StdEncoding.EncodeToString(append(append(der, '\n'), c.Request.Suite...))
	proof, err := egret.EnrolProof(secret, der, c.Request.Suite)
	noErr(t, err)
	expect(t, proof == c.Request.Proof, "%s: the proof is not remade byte for byte", c.Name)
	expect(t, input == c.ProofInput, "%s: the proof input is not the pinned one", c.Name)
	noErr(t, c.Request.Valid())
}

// @obligation AC-66
// TestAC66EgretSitesGoThroughTheJobs proves the Egret-module sites run through the jobs with the bytes they had: the
// server key is made and read back through the signing.request job, the sync-call signer signs one ECDSA P-256 lock
// that verifies as before under the connector key id Egret pins, the fingerprint is the SHA-256 of the key's DER, the
// executor's image key is a key record, and the erase receipt fingerprint is byte-identical to the HMAC-SHA256 it was.
func TestAC66EgretSitesGoThroughTheJobs(t *testing.T) {
	key, encoded, err := egret.NewServerKey()
	noErr(t, err)
	expect(t, key.Algorithm() == cryptojob.AlgECDSAP256, "got %v, want an ECDSA P-256 key from the job", key)
	back, err := egret.ParseKey(encoded)
	noErr(t, err)
	expect(t, back.ID() == key.ID(), "got %v, want the same key read back", back)
	_, err = egret.ParseKey(notBase64)
	refuses(t, err, "an unreadable key")
	_, err = egret.ParseKey(base64.StdEncoding.EncodeToString([]byte("not a key")))
	refuses(t, err, "a key that is not PKCS8")
	parsed, err := x509.ParsePKIXPublicKey(key.Public().Bytes)
	noErr(t, err)
	sum := sha256.Sum256(key.Public().Bytes)
	id, _ := egret.ServerKeyID(parsed)
	expect(t, id == "connector:"+hex.EncodeToString(sum[:]), "got server key id %s, want the SHA-256 of the DER", id)
	fingerprint, _ := egret.Fingerprint(parsed)
	fromRecord, _ := egret.Fingerprint(key.Public())
	expect(t, strings.ReplaceAll(fingerprint, " ", "") == hex.EncodeToString(sum[:]), "got fingerprint %s", fingerprint)
	expect(t, fromRecord == fingerprint, "got %s from the key record, want %s", fromRecord, fingerprint)
	syncCallIsOneECDSALock(t, key, parsed.(*ecdsa.PublicKey), id)
	keyEdgesRefuse(t, key, parsed)
	image := egret.Executor{ImageKey: key.Public()}.ImageKey
	expect(t, image.ID == key.ID(), "the executor's image key is not a key record")
	eraseFingerprintIsTheSame(t)
}

func syncCallIsOneECDSALock(t *testing.T, key cryptojob.PrivateKey, public *ecdsa.PublicKey, id string) {
	t.Helper()
	signer, err := egret.ServerSigner(key)
	noErr(t, err)
	expect(t, signer.KeyID() == id, "got %s, want the signer under the connector key id", signer.KeyID())
	envelope, err := egret.SignDocument(signer, dsse.PayloadTypeC9SyncCall, map[string]int{"sequence": 1})
	noErr(t, err)
	var env dsse.Envelope
	_ = json.Unmarshal(envelope, &env)
	expect(t, len(env.Signatures) == 1, "got %d signatures, want one lock", len(env.Signatures))
	expect(t, env.Signatures[0].KeyID == id, "got kid %s, want the connector key id", env.Signatures[0].KeyID)
	payload, _ := base64.StdEncoding.DecodeString(env.Payload)
	raw, _ := base64.StdEncoding.DecodeString(env.Signatures[0].Sig)
	digest := sha256.Sum256(dsse.PAE(env.PayloadType, payload))
	expect(t, ecdsa.VerifyASN1(public, digest[:], raw), "the sync call is not ECDSA P-256 over the PAE bytes")
	_, err = signer.Sign("", payload)
	refuses(t, err, "a document with no payload type")
}

func keyEdgesRefuse(t *testing.T, key cryptojob.PrivateKey, public any) {
	t.Helper()
	_, err := egret.ServerSigner(nil)
	refuses(t, err, "a signer with no key")
	lattice, _, err := cryptojob.NewSigningKey(suite.JobSignLongLived, cryptojob.AlgMLDSA65, "g1", nil)
	noErr(t, err)
	_, err = egret.ServerSigner(lattice)
	refuses(t, err, "a sync-call signer over an ML-DSA key")
	_, err = egret.SignRequest(lattice, egret.Suite(), "POST", "/p", nil, time.Now(), "n")
	refuses(t, err, "a request signed with an ML-DSA key (D170)")
	_, err = egret.NewEnrolmentWithKey(key, "c", "not a key")
	refuses(t, err, "an enrolment over a document key that does not read")
	_, err = egret.NewEnrolmentWithKey(nil, "c", public)
	refuses(t, err, "an enrolment with no key")
}

func eraseFingerprintIsTheSame(t *testing.T) {
	t.Helper()
	salt := []byte("erase salt, test only")
	target := erase.Target{Scope: erase.ScopeSubject, Subject: erase.Subject{Kind: "email", ID: "a@example.test"}}
	mac := hmac.New(sha256.New, salt)
	mac.Write([]byte(target.Scope + "\x00" + target.Subject.Kind + "\x00" + target.Subject.ID))
	got := erase.ReceiptFingerprint(salt, target)
	expect(t, string(got) == "sha256:"+hex.EncodeToString(mac.Sum(nil)), "got receipt fingerprint %s", got)
	expect(t, erase.ReceiptFingerprint(nil, target) == "", "a fingerprint was made with no salt")
}

// @obligation AC-70
// TestAC70TheClientToEgretIsTLS13WithTheSuiteKeyExchange proves the Baori server's client to Egret goes through the
// Baori fence constructor: against a listener that offers only TLS 1.2 it fails at the handshake, and against one
// with TLS 1.3 it agrees X25519MLKEM768 and records the agreement as a Baori destination.
func TestAC70TheClientToEgretIsTLS13WithTheSuiteKeyExchange(t *testing.T) {
	s, err := suite.Load()
	noErr(t, err)
	client, err := transit.ForBaori(s, nil)
	noErr(t, err)
	expect(t, client.MinVersion == tls.VersionTLS13, "got minimum %x, want TLS 1.3", client.MinVersion)
	expect(t, slices.Equal(client.CurvePreferences, []tls.CurveID{tls.X25519MLKEM768}),
		"got %v, want X25519MLKEM768 only", client.CurvePreferences)
	recorder := transit.NewFileRecorder("")
	transit.SetShared(recorder)
	t.Cleanup(func() { transit.SetShared(nil) })
	old := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	old.TLS = &tls.Config{MaxVersion: tls.VersionTLS12} //nolint:gosec // a TLS 1.2-only listener the client must refuse
	old.StartTLS()
	defer old.Close()
	_, err = get(t, old)
	refuses(t, err, "a TLS 1.2-only listener")
	current := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer current.Close()
	state, err := get(t, current)
	noErr(t, err)
	expect(t, state.Version == tls.VersionTLS13, "got version %x, want TLS 1.3", state.Version)
	expect(t, state.CurveID == tls.X25519MLKEM768, "got %v, want X25519MLKEM768", state.CurveID)
	agreed, _ := recorder.List()
	expect(t, len(agreed) > 0, "no agreement was recorded")
	expect(t, agreed[len(agreed)-1].Class == transit.ClassBaori, "got %+v, want a Baori destination", agreed)
	_, err = egret.NewHTTPClient(notBase64)
	refuses(t, err, "a CA that is neither PEM nor base64")
}

// get sends one request through the Egret client pinned to the listener's certificate.
func get(t *testing.T, server *httptest.Server) (tls.ConnectionState, error) {
	t.Helper()
	ca := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
	client, err := egret.NewHTTPClient(ca)
	if err != nil {
		t.Fatal(err)
	}
	request, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, http.NoBody)
	answer, err := client.Do(request)
	if err != nil {
		return tls.ConnectionState{}, err
	}
	_ = answer.Body.Close()
	if answer.TLS == nil {
		return tls.ConnectionState{}, errors.New("no TLS")
	}
	return *answer.TLS, nil
}
