package passkey

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"html"
	"log/slog"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

const (
	origin  = "https://runtime.example.test"
	personA = "01M8A2B3C4D5E6F7G8H9J0K1M2"
	personB = "01M89HTRXP29V1Q0SWGP814FR5"
	digestA = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	digestB = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// clock is the injected clock of a test; tests move it and never sleep.
type clock struct{ now time.Time }

func (c *clock) Now() time.Time          { return c.now }
func (c *clock) advance(d time.Duration) { c.now = c.now.Add(d) }

// authenticator is a software ES256 authenticator: it makes the registration and the assertions a browser passkey
// would, with fields a test can bend.
type authenticator struct {
	key     *ecdsa.PrivateKey
	id      []byte
	counter uint32
	// an authenticator that does not count, such as a synced platform passkey
	still  bool
	origin string
	rpID   string
	flags  byte
	alg    int
	kind   string
}

func newAuthenticator(t *testing.T) *authenticator {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id := make([]byte, 16)
	_, _ = rand.Read(id)
	return &authenticator{
		key: key, id: id, origin: origin, rpID: "runtime.example.test", flags: flagUP | flagUV,
		alg: algES256,
	}
}

// cborHead encodes a CBOR head with a two-byte argument for anything past 23, which a reader takes too.
func cborHead(major byte, value int) []byte {
	if value < 24 {
		return []byte{major<<5 | byte(value&0x1f)}
	}
	return binary.BigEndian.AppendUint16([]byte{major<<5 | 25}, uint16(value&0xffff))
}

func cborInt(value int) []byte {
	if value < 0 {
		return cborHead(majorNegative, -1-value)
	}
	return cborHead(majorUnsigned, value)
}

func cborBytes(major byte, value []byte) []byte {
	return append(cborHead(major, len(value)), value...)
}

// coseOf encodes the authenticator's key as a COSE key with its algorithm.
func (a *authenticator) coseOf() []byte {
	point, _ := a.key.PublicKey.Bytes()
	out := cborHead(majorMap, 5)
	out = append(out, cborInt(coseKty)...)
	out = append(out, cborInt(ktyEC2)...)
	out = append(out, cborInt(coseAlg)...)
	out = append(out, cborInt(a.alg)...)
	out = append(out, cborInt(coseCrv)...)
	out = append(out, cborInt(crvP256)...)
	out = append(out, cborInt(coseX)...)
	out = append(out, cborBytes(majorBytes, point[1:33])...)
	out = append(out, cborInt(coseY)...)
	return append(out, cborBytes(majorBytes, point[33:])...)
}

func (a *authenticator) authData(withKey bool) []byte {
	sum := sha256.Sum256([]byte(a.rpID))
	out := append([]byte{}, sum[:]...)
	flags := a.flags
	if withKey {
		flags |= flagAT
	}
	out = append(out, flags)
	out = binary.BigEndian.AppendUint32(out, a.counter)
	if withKey {
		out = append(out, make([]byte, aaguidLen)...)
		out = binary.BigEndian.AppendUint16(out, uint16(len(a.id)&0xffff))
		out = append(out, a.id...)
		out = append(out, a.coseOf()...)
	}
	return out
}

func (a *authenticator) clientData(kind string, challenge []byte) []byte {
	if a.kind != "" {
		kind = a.kind
	}
	raw, _ := json.Marshal(map[string]any{
		"type": kind, "challenge": base64.RawURLEncoding.EncodeToString(challenge), "origin": a.origin,
	})
	return raw
}

// register answers an enrol challenge with attestation "none".
func (a *authenticator) register(c seams.Challenge) Registration {
	object := cborHead(majorMap, 3)
	object = append(object, cborBytes(majorText, []byte("fmt"))...)
	object = append(object, cborBytes(majorText, []byte("none"))...)
	object = append(object, cborBytes(majorText, []byte("attStmt"))...)
	object = append(object, cborHead(majorMap, 0)...)
	object = append(object, cborBytes(majorText, []byte("authData"))...)
	object = append(object, cborBytes(majorBytes, a.authData(true))...)
	return Registration{
		ChallengeID: c.ID, CredentialID: a.id, ClientDataJSON: a.clientData("webauthn.create", c.Bytes),
		AttestationObject: object,
	}
}

// assert answers a challenge with the next sign counter.
func (a *authenticator) assert(c seams.Challenge) seams.Assertion {
	if !a.still {
		a.counter++
	}
	data := a.authData(false)
	client := a.clientData("webauthn.get", c.Bytes)
	sum := sha256.Sum256(client)
	digest := sha256.Sum256(append(append([]byte{}, data...), sum[:]...))
	signature, _ := ecdsa.SignASN1(rand.Reader, a.key, digest[:])
	return seams.Assertion{
		ChallengeID: c.ID, CredentialID: a.id, ClientDataJSON: client, AuthenticatorData: data, Signature: signature,
	}
}

// rig is a verifier over a temporary folder with a policy of two people and a log the test can read.
type rig struct {
	t       *testing.T
	dir     string
	clock   *clock
	persons []string
	log     *bytes.Buffer
	v       *Verifier
	// the enrol code a test holds on to
	code string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{
		t: t, dir: t.TempDir(), clock: &clock{now: time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)},
		persons: []string{personA, personB}, log: &bytes.Buffer{},
	}
	v, err := New(Options{
		Dir: r.dir, Origin: origin, Now: r.clock.Now, Log: slog.New(slog.NewJSONHandler(r.log, nil)),
		Persons: func(context.Context) ([]string, error) { return r.persons, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	r.v = v
	return r
}

// enrol registers a new authenticator for a person through an enrol code.
func (r *rig) enrol(person string) *authenticator {
	r.t.Helper()
	a := newAuthenticator(r.t)
	if err := r.enrolWith(person, a); err != nil {
		r.t.Fatalf("enrolling: %v", err)
	}
	return a
}

func (r *rig) enrolWith(person string, a *authenticator) error {
	r.t.Helper()
	code, err := IssueCode(r.dir, person, r.clock.now)
	if err != nil {
		r.t.Fatal(err)
	}
	c, err := r.v.Challenge(context.Background(), PurposeEnrol, "")
	if err != nil {
		r.t.Fatal(err)
	}
	_, err = r.v.Enrol(context.Background(), code, a.register(c))
	return err
}

func (r *rig) challenge(purpose seams.Purpose, binding string) seams.Challenge {
	r.t.Helper()
	c, err := r.v.Challenge(context.Background(), purpose, binding)
	if err != nil {
		r.t.Fatal(err)
	}
	return c
}

func mustKey(f *testing.F) *ecdsa.PrivateKey {
	f.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		f.Fatal(err)
	}
	return key
}

func (c *clock) Sleep(ctx context.Context, d time.Duration) error {
	c.advance(d)
	return ctx.Err()
}

// issue makes an enrol code for a person, as the server command does now.
func (r *rig) issue(person string) string {
	r.t.Helper()
	code, err := IssueCode(r.dir, person, r.clock.now)
	if err != nil {
		r.t.Fatal(err)
	}
	return code
}

// said is a refusal as a person meets it: its status, its code and its sentence.
type said struct {
	status         int
	code, sentence string
}

func saidByChallenge(t *testing.T, answer *httptest.ResponseRecorder) said {
	t.Helper()
	var body struct {
		Code     string `json:"code"`
		Sentence string `json:"sentence"`
	}
	if err := json.Unmarshal(answer.Body.Bytes(), &body); err != nil {
		t.Fatalf("got %d %s, want a refusal: %v", answer.Code, answer.Body, err)
	}
	return said{answer.Code, body.Code, body.Sentence}
}

func saidByPage(t *testing.T, answer *httptest.ResponseRecorder) said {
	t.Helper()
	alert := regexp.MustCompile(`role="alert" data-code="([^"]+)">([^<]+)</p>`).FindStringSubmatch(answer.Body.String())
	if alert == nil {
		t.Fatalf("got %d %s, want a refusal page", answer.Code, answer.Body)
	}
	return said{answer.Code, alert[1], html.UnescapeString(alert[2])}
}
