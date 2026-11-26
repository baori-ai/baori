package viewlink

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// The ids the fixtures use: a person in the policy, one outside it, the project, the server and the people document.
const (
	person      = "01J0000000000000000000000A"
	stranger    = "01J0000000000000000000000B"
	project     = "acme"
	server      = "srv-1"
	environment = "staging"
	egretOrigin = "https://egret.example"
	peopleDoc   = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
)

// credential is the passkey credential registered to person, and otherCredential the one registered to stranger.
func credential() []byte      { return []byte("credential-of-person") }
func otherCredential() []byte { return []byte("credential-of-stranger") }

// begin is when every fixture's clock starts.
func begin() time.Time { return time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC) }

// changedFile is the one file the fixture's AI diff changes.
const changedFile = "app/main.ts"

// failIf fails the test with the message when bad.
func failIf(t *testing.T, bad bool, format string, args ...any) {
	t.Helper()
	if bad {
		t.Fatalf(format, args...)
	}
}

// engineClock is the limiter's clock over the fixture's time.
type engineClock struct{ now *time.Time }

func (c engineClock) Now() time.Time                             { return *c.now }
func (c engineClock) Sleep(context.Context, time.Duration) error { return nil }

// memPolicies is a PolicyStore holding one current policy, or none, or failing.
type memPolicies struct {
	current []byte
	err     error
}

func (m *memPolicies) Current() (chain.Signed, bool, error) {
	if m.err != nil {
		return chain.Signed{}, false, m.err
	}
	if m.current == nil {
		return chain.Signed{}, false, nil
	}
	return chain.Signed{Digest: chain.DigestOf(m.current), Payload: m.current}, true, nil
}

func (m *memPolicies) Accepted(string) (chain.Signed, bool, error) { return chain.Signed{}, false, nil }
func (m *memPolicies) Append(chain.Signed) error                   { return nil }
func (m *memPolicies) History() ([]chain.Signed, error)            { return nil, nil }

// failingPeople is a PeopleStore that fails every read.
type failingPeople struct{}

func (failingPeople) Put(context.Context, seams.PeopleDocument) error { return nil }

func (failingPeople) Get(context.Context, string) (seams.PeopleDocument, error) {
	return seams.PeopleDocument{}, errors.New("people store down")
}

// failingDiffs is a DiffSource whose mark or diff fails.
type failingDiffs struct {
	seams.FakeDiffSource
	markErr, diffErr error
}

func (f *failingDiffs) Mark(ctx context.Context, env string) (seams.AIMark, error) {
	if f.markErr != nil {
		return seams.AIMark{}, f.markErr
	}
	return f.FakeDiffSource.Mark(ctx, env)
}

func (f *failingDiffs) AIDiff(ctx context.Context, env string, maxLines int) (seams.Diff, error) {
	if f.diffErr != nil {
		return seams.Diff{}, f.diffErr
	}
	return f.FakeDiffSource.AIDiff(ctx, env, maxLines)
}

// fixture is one viewing link set up with fakes: Egret's statement key, a policy holding person, a people document,
// an AI diff, a passkey registered to person and to stranger, spent links on disk and a log in memory.
type fixture struct {
	at       *time.Time
	signer   dsse.Signer
	opts     Options
	passkeys *seams.FakePasskeyVerifier
	policies *memPolicies
	logs     *bytes.Buffer
	handler  http.Handler
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	at := begin()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	failIf(t, err != nil, "making a key: %v", err)
	signer, err := dsse.NewSigner("egret-statement", dsse.SchemeECDSAP256SHA256, key)
	failIf(t, err != nil, "making a signer: %v", err)
	now := func() time.Time { return at }
	people := &seams.FakePeopleStore{}
	failIf(t, people.Put(t.Context(), seams.PeopleDocument{
		Digest: peopleDoc, Project: project, Environment: environment, People: []string{"ana@acme.example"},
	}) != nil, "storing the people document")
	passkeys := &seams.FakePasskeyVerifier{Now: now, RPID: "srv.example", Credentials: map[string]string{
		hex.EncodeToString(credential()): person, hex.EncodeToString(otherCredential()): stranger,
	}}
	spent, err := OpenSpent(filepath.Join(t.TempDir(), "view-links.json"), now)
	failIf(t, err != nil, "opening spent links: %v", err)
	logs := &bytes.Buffer{}
	f := &fixture{at: &at, signer: signer, passkeys: passkeys, logs: logs, policies: &memPolicies{
		current: policyWith(t, person, peopleDoc),
	}}
	f.opts = Options{
		Now: now,
		Keys: func(context.Context) ([]dsse.Key, error) {
			return []dsse.Key{{ID: "egret-statement", Scheme: dsse.SchemeECDSAP256SHA256, Public: &key.PublicKey}}, nil
		},
		Policies: f.policies, People: people, Passkeys: passkeys, Spent: spent,
		Diffs:   aiDiff(),
		Limiter: chain.NewLimiter(engineClock{now: &at}), EgretOrigin: egretOrigin, Server: server,
		Log: slog.New(slog.NewJSONHandler(logs, nil)), Counts: &Counts{},
	}
	f.opts.Limiter.PerMinute = 1000
	f.handler = NewHandler(f.opts)
	return f
}

// aiDiff is a diff source with two AI releases changing one line of changedFile.
func aiDiff() *seams.FakeDiffSource {
	return &seams.FakeDiffSource{
		Marks: map[string]seams.AIMark{environment: {Environment: environment, ReleasesByAI: 2}},
		Diffs: map[string]seams.Diff{environment: {
			Files: []seams.DiffFile{{Path: changedFile, Added: 1, Removed: 1}},
			Lines: []seams.DiffLine{{Op: '-', File: changedFile, Text: "old"}, {Op: '+', File: changedFile, Text: "new"}},
		}},
	}
}

// policyWith is a current trust policy payload whose one key belongs to holder and whose environment names doc.
func policyWith(t *testing.T, holder, doc string) []byte {
	t.Helper()
	raw, err := json.Marshal(contract.TrustPolicy{
		Project: project, Keys: []contract.TrustPolicyKeysItem{{Person: holder}},
		Environments: map[string]contract.TrustPolicyEnvironmentsValue{
			environment: {Reach: contract.TrustPolicyEnvironmentsValueReach{PeopleDocument: contract.Digest(doc)}},
		},
	})
	failIf(t, err != nil, "encoding a policy: %v", err)
	return raw
}

// linkOf is a valid link for person and purpose, issued now and living 60 seconds.
func (f *fixture) linkOf(purpose string) contract.ViewLink {
	return contract.ViewLink{
		Nonce: "nonce-" + strings.Repeat("a", 20) + purpose, Person: person, Environment: environment, Purpose: purpose,
		Audience:  contract.ViewLinkAudience{Project: project, Server: server},
		IssuedAt:  contract.UtcTime(f.at.Format(time.RFC3339)),
		ExpiresAt: contract.UtcTime(f.at.Add(MaxLife).Format(time.RFC3339)),
	}
}

// header signs a payload as Egret's statement key would and encodes it for the Baori-View-Link header.
func (f *fixture) header(t *testing.T, payload any) string {
	t.Helper()
	raw, err := json.Marshal(payload)
	failIf(t, err != nil, "encoding a link: %v", err)
	envelope, err := f.signer.Sign(dsse.PayloadTypeC9ViewLink, raw)
	failIf(t, err != nil, "signing a link: %v", err)
	return base64.RawURLEncoding.EncodeToString(envelope)
}

// assertion answers a fresh challenge for purpose view bound to nonce with the credential given.
func (f *fixture) assertion(t *testing.T, nonce string, cred []byte) assertionBody {
	t.Helper()
	c, err := f.passkeys.Challenge(t.Context(), seams.PurposeView, nonce)
	failIf(t, err != nil, "making a challenge: %v", err)
	return assertionBody{
		ChallengeID: c.ID, CredentialID: b64(cred), ClientDataJSON: b64([]byte("{}")),
		AuthenticatorData: b64([]byte("auth")), Signature: b64(c.Bytes),
	}
}

func b64(raw []byte) string { return base64.RawURLEncoding.EncodeToString(raw) }

// post sends a view with a header link, an address query and a body.
func (f *fixture) post(t *testing.T, header, query string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	failIf(t, err != nil, "encoding a body: %v", err)
	target := "/_baori/v1/view"
	if query != "" {
		target += "?" + query
	}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, target, bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	if header != "" {
		r.Header.Set(chain.ViewLinkHeader, header)
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, r)
	return rec
}

// view sends a link with a valid passkey answer for it.
func (f *fixture) view(t *testing.T, link contract.ViewLink) *httptest.ResponseRecorder {
	t.Helper()
	return f.post(t, f.header(t, link), "", f.assertion(t, link.Nonce, credential()))
}

// refusedWith fails unless the answer is the status and code, with the code's page sentence.
func refusedWith(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var body refusalBody
	failIf(t, json.Unmarshal(rec.Body.Bytes(), &body) != nil, "got body %s, want a refusal", rec.Body.String())
	failIf(t, rec.Code != status || body.Code != code || body.Sentence != sentenceOf(code),
		"got %d %+v, want %d %s with its sentence", rec.Code, body, status, code)
}

// answered reads an answered view.
func answered(t *testing.T, rec *httptest.ResponseRecorder) Answer {
	t.Helper()
	failIf(t, rec.Code != http.StatusOK, "got %d %s, want an answer", rec.Code, rec.Body.String())
	var answer Answer
	failIf(t, json.Unmarshal(rec.Body.Bytes(), &answer) != nil, "got body %s, want an answer", rec.Body.String())
	return answer
}
