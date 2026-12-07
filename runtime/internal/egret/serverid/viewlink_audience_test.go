package serverid_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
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
	"github.com/baori-ai/baori/runtime/internal/egret/serverid"
	"github.com/baori-ai/baori/runtime/internal/egret/viewlink"
)

const (
	person  = "01J0000000000000000000000A"
	project = "acme"
)

type clock struct{ at *time.Time }

func (c clock) Now() time.Time                             { return *c.at }
func (c clock) Sleep(context.Context, time.Duration) error { return nil }

type onePolicy struct{ raw []byte }

func (o onePolicy) Current() (chain.Signed, bool, error) {
	return chain.Signed{Digest: chain.DigestOf(o.raw), Payload: o.raw}, true, nil
}
func (onePolicy) Accepted(string) (chain.Signed, bool, error) { return chain.Signed{}, false, nil }
func (onePolicy) Append(chain.Signed) error                   { return nil }
func (onePolicy) History() ([]chain.Signed, error)            { return nil, nil }

// rig is a viewing link handler whose server name is the one serverid gives for the settings, with Egret's key.
type rig struct {
	at       time.Time
	signer   dsse.Signer
	passkeys *seams.FakePasskeyVerifier
	handler  http.Handler
}

func newRig(t *testing.T, settings map[string]string) rig {
	t.Helper()
	at := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := dsse.NewSigner("egret-statement", dsse.SchemeECDSAP256SHA256, key)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := json.Marshal(contract.TrustPolicy{
		Project: project, Keys: []contract.TrustPolicyKeysItem{{Person: person}},
		Environments: map[string]contract.TrustPolicyEnvironmentsValue{"staging": {}},
	})
	if err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return at }
	passkeys := &seams.FakePasskeyVerifier{Now: now, RPID: srvHostKey}
	spent, err := viewlink.OpenSpent(filepath.Join(t.TempDir(), "view-links.json"), now)
	if err != nil {
		t.Fatal(err)
	}
	limiter := chain.NewLimiter(clock{at: &at})
	limiter.PerMinute = 1000
	handler := viewlink.NewHandler(viewlink.Options{
		Now: now, Policies: onePolicy{raw: policy}, People: &seams.FakePeopleStore{}, Passkeys: passkeys,
		Spent: spent, Limiter: limiter, EgretOrigin: "https://egret.example",
		Keys: func(context.Context) ([]dsse.Key, error) {
			return []dsse.Key{{ID: "egret-statement", Scheme: dsse.SchemeECDSAP256SHA256, Public: &key.PublicKey}}, nil
		},
		Server: serverid.Name(func(name string) string { return settings[name] }),
	})
	return rig{at: at, signer: signer, passkeys: passkeys, handler: handler}
}

// view opens a viewing link signed for the audience server and gives the answer's status and, for a refusal, its code.
func (r rig) view(t *testing.T, audience string) (int, string) {
	t.Helper()
	link := contract.ViewLink{
		Nonce: "nonce-" + strings.Repeat("a", 20), Person: person, Environment: "staging",
		Purpose: viewlink.PurposeNames, Audience: contract.ViewLinkAudience{Project: project, Server: audience},
		IssuedAt:  contract.UtcTime(r.at.Format(time.RFC3339)),
		ExpiresAt: contract.UtcTime(r.at.Add(viewlink.MaxLife).Format(time.RFC3339)),
	}
	payload, err := json.Marshal(link)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := r.signer.Sign(dsse.PayloadTypeC9ViewLink, payload)
	if err != nil {
		t.Fatal(err)
	}
	challenge, err := r.passkeys.Challenge(t.Context(), seams.PurposeView, link.Nonce)
	if err != nil {
		t.Fatal(err)
	}
	b64 := base64.RawURLEncoding.EncodeToString
	body, err := json.Marshal(map[string]string{
		"challenge_id": challenge.ID, "credential_id": b64([]byte("x")), "client_data_json": b64([]byte("{}")),
		"authenticator_data": b64([]byte("auth")), "signature": b64(challenge.Bytes),
	})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/_baori/v1/view", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(chain.ViewLinkHeader, b64(envelope))
	rec := httptest.NewRecorder()
	r.handler.ServeHTTP(rec, request)
	var refusal struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &refusal)
	return rec.Code, refusal.Code
}

// @obligation AC-22
// TestAC22ALinkSignedForTheReportedNamePassesTheAudienceCheckAndAnotherNameIsRefused proves the name the server
// reports to Egret is the name the viewing link's audience.server is checked against: a link for it is not refused as
// view-link-bad, and a link for any other name is.
func TestAC22ALinkSignedForTheReportedNamePassesTheAudienceCheckAndAnotherNameIsRefused(t *testing.T) {
	for _, settings := range []map[string]string{
		{serverid.OriginSetting: srvPort + "/"},
		{serverid.OriginSetting: srvOrigin, serverid.NameSetting: frontName},
	} {
		rig := newRig(t, settings)
		reported := serverid.Of(func(name string) string { return settings[name] }).Name
		if status, code := rig.view(t, reported); code == chain.CodeViewLinkBad {
			t.Errorf("%v: a link for %q gave %d %s", settings, reported, status, code)
		}
		if status, code := rig.view(t, "other.example"); code != chain.CodeViewLinkBad {
			t.Errorf("%v: a link for another name gave %d %s, want view-link-bad", settings, status, code)
		}
	}
}
