package compare

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/viewlink"
)

const (
	person      = "01J0000000000000000000000A"
	project     = "acme"
	server      = "srv-1"
	egretOrigin = "https://egret.example"
)

// memPolicies holds one current policy.
type memPolicies struct{ current []byte }

func (m *memPolicies) Current() (chain.Signed, bool, error) {
	return chain.Signed{Digest: chain.DigestOf(m.current), Payload: m.current}, true, nil
}

func (m *memPolicies) Accepted(string) (chain.Signed, bool, error) { return chain.Signed{}, false, nil }
func (m *memPolicies) Append(chain.Signed) error                   { return nil }
func (m *memPolicies) History() ([]chain.Signed, error)            { return nil, nil }

type clock struct{ now *time.Time }

func (c clock) Now() time.Time                             { return *c.now }
func (c clock) Sleep(context.Context, time.Duration) error { return nil }

// fixture is the compare handler set up with fakes: Egret's statement key, a policy holding person with a staging and
// a production environment, a passkey registered to person, and a store of releases.
type fixture struct {
	at       *time.Time
	links    int
	signer   dsse.Signer
	passkeys *seams.FakePasskeyVerifier
	releases *memReleases
	logs     *bytes.Buffer
	handler  http.Handler
	options  Options
}

// policyJSON is a current trust policy holding person, with a staging and a production environment.
func policyJSON() []byte {
	policy, _ := json.Marshal(contract.TrustPolicy{
		Project: project, Keys: []contract.TrustPolicyKeysItem{{Person: person}},
		Environments: map[string]contract.TrustPolicyEnvironmentsValue{"staging": {}, "production": {}},
	})
	return policy
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	at := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("making a key: %v", err)
	}
	signer, err := dsse.NewSigner("egret-statement", dsse.SchemeECDSAP256SHA256, key)
	if err != nil {
		t.Fatalf("making a signer: %v", err)
	}
	now := func() time.Time { return at }
	passkeys := &seams.FakePasskeyVerifier{Now: now, RPID: "srv.example", Credentials: map[string]string{
		hex.EncodeToString([]byte("credential")): person,
	}}
	spent, err := viewlink.OpenSpent(filepath.Join(t.TempDir(), "spent.json"), now)
	if err != nil {
		t.Fatalf("opening spent links: %v", err)
	}
	policy := policyJSON()
	limiter := chain.NewLimiter(clock{now: &at})
	limiter.PerMinute = 1000
	logs := &bytes.Buffer{}
	f := &fixture{
		at: &at, signer: signer, passkeys: passkeys, releases: &memReleases{by: map[string][]Release{}}, logs: logs,
	}
	f.options = Options{
		View: viewlink.Options{
			Now: now,
			Keys: func(context.Context) ([]dsse.Key, error) {
				return []dsse.Key{{ID: "egret-statement", Scheme: dsse.SchemeECDSAP256SHA256, Public: &key.PublicKey}}, nil
			},
			Policies: &memPolicies{current: policy}, People: &seams.FakePeopleStore{}, Passkeys: passkeys, Spent: spent,
			Limiter: limiter, EgretOrigin: egretOrigin, Server: server, Log: slog.New(slog.NewJSONHandler(logs, nil)),
			Counts: &viewlink.Counts{},
		},
		Releases: f.releases,
	}
	f.handler = NewHandler(f.options)
	return f
}

// memReleases is a store of releases by environment, newest first.
type memReleases struct{ by map[string][]Release }

func (m *memReleases) List(_ context.Context, environment string) ([]Release, error) {
	return m.by[environment], nil
}

// live puts a release first in an environment, the way a release going live does.
func (m *memReleases) live(environment string, sequence int64, payload []byte) {
	one := Release{Environment: environment, Digest: chain.DigestOf(payload), Sequence: sequence, Payload: payload}
	m.by[environment] = append([]Release{one}, m.by[environment]...)
}

// linkOf is a valid link for person and purpose and environment, with its own nonce.
func (f *fixture) linkOf(purpose, environment string) contract.ViewLink {
	f.links++
	return contract.ViewLink{
		Nonce: "nonce-" + strings.Repeat("a", 20) + strconv.Itoa(f.links), Person: person, Environment: environment,
		Purpose:   purpose,
		Audience:  contract.ViewLinkAudience{Project: project, Server: server},
		IssuedAt:  contract.UtcTime(f.at.Format(time.RFC3339)),
		ExpiresAt: contract.UtcTime(f.at.Add(viewlink.MaxLife).Format(time.RFC3339)),
	}
}

// post sends a link with a valid passkey answer to a route.
func (f *fixture) post(t *testing.T, route string, link contract.ViewLink) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(link)
	envelope, err := f.signer.Sign(dsse.PayloadTypeC9ViewLink, raw)
	if err != nil {
		t.Fatalf("signing a link: %v", err)
	}
	c, err := f.passkeys.Challenge(t.Context(), seams.PurposeView, link.Nonce)
	if err != nil {
		t.Fatalf("making a challenge: %v", err)
	}
	b64 := base64.RawURLEncoding.EncodeToString
	body, _ := json.Marshal(map[string]string{
		"challenge_id": c.ID, "credential_id": b64([]byte("credential")), "client_data_json": b64([]byte("{}")),
		"authenticator_data": b64([]byte("auth")), "signature": b64(c.Bytes),
	})
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, route, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(chain.ViewLinkHeader, base64.RawURLEncoding.EncodeToString(envelope))
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, r)
	return rec
}

func (f *fixture) get(t *testing.T, route string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, route, nil))
	return rec
}

// answerOf reads an answered compare view.
func answerOf(t *testing.T, rec *httptest.ResponseRecorder) Answer {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d %s, want an answer", rec.Code, rec.Body.String())
	}
	var answer Answer
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
		t.Fatalf("got body %s, want an answer: %v", rec.Body.String(), err)
	}
	return answer
}

// refusal is the JSON of a refused view.
type refusal struct {
	Code     string `json:"code"`
	Sentence string `json:"sentence"`
}
