package road

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

const (
	project      = "P-01M89HTRXP29V1Q0SWGP814FR5"
	policyDigest = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
	staging      = "staging"
)

// now is the fixed clock every road test reads.
var now = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC) //nolint:gochecknoglobals // a fixed test clock

// The fields the test documents name more than once, a folder nothing can be written in, and the live stage.
const (
	fieldContract = "contract_version"
	fieldIssued   = "issued_at"
	fieldSequence = "sequence"
	signerKey     = "laptop"
	fieldExpires  = "expires_at"
	fieldServing  = "serving_release_digest"
	fieldDigest   = "digest"
	unwritable    = "/dev/null/none"
	live          = string(seams.StageLive)
)

func clockNow() time.Time { return now }

// policies is a chain.PolicyStore holding one policy digest, or none.
type policies struct {
	digest string
	err    error
}

func (p policies) Current() (chain.Signed, bool, error) {
	return chain.Signed{Digest: p.digest}, p.digest != "", p.err
}
func (policies) Accepted(string) (chain.Signed, bool, error) { return chain.Signed{}, false, nil }
func (policies) Append(chain.Signed) error                   { return nil }
func (policies) History() ([]chain.Signed, error)            { return nil, nil }

// trustPolicy is the policy the fake signers answer with: one test environment, staging.
func trustPolicy() contract.TrustPolicy {
	return contract.TrustPolicy{
		Project:      contract.ProjectId(project),
		Environments: map[string]contract.TrustPolicyEnvironmentsValue{staging: {Rules: "test"}},
	}
}

func signedBy(kind seams.SignerKind) seams.SignedBy {
	return seams.SignedBy{
		KeyIDs: []string{signerKey}, Persons: []string{"01J0000000000000000000000P"}, Kind: kind,
		PolicyDigest: policyDigest, PolicySequence: 3, Policy: trustPolicy(),
	}
}

// envelope signs claims as a DSSE envelope of a payload type with a fresh key.
func envelope(t *testing.T, pt dsse.PayloadType, claims any) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := dsse.NewSigner("laptop", dsse.SchemeECDSAP256SHA256, key)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := signer.Sign(pt, payload)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// sent is what a handler answered.
type sent struct {
	status int
	code   string
	body   map[string]any
	header http.Header
}

func send(t *testing.T, h http.Handler, method, path, contentType string, body []byte) sent {
	t.Helper()
	r := httptest.NewRequestWithContext(context.Background(), method, path, bytes.NewReader(body))
	r.Header.Set("Content-Type", contentType)
	mux := http.NewServeMux()
	for _, pattern := range []string{
		chain.DesiredPattern, chain.TrustedRootPattern, chain.PeoplePattern, chain.RollbackPattern,
		chain.ApprovedPattern, chain.PullPattern,
	} {
		mux.Handle(pattern, h)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	raw, _ := io.ReadAll(w.Body)
	out := sent{status: w.Code, header: w.Header(), body: map[string]any{}}
	_ = json.Unmarshal(raw, &out.body)
	out.code, _ = out.body["code"].(string)
	return out
}

func (s sent) is(t *testing.T, status int, code string) {
	t.Helper()
	if s.status != status || s.code != code {
		t.Fatalf("got %d %q (%v), want %d %q", s.status, s.code, s.body, status, code)
	}
}

// roomy is a per-caller limiter wide enough for a test that sends many requests from one address.
func roomy() *chain.Limiter {
	return &chain.Limiter{PerMinute: 1000, InFlight: 10, Clock: clock{now: clockNow}}
}
