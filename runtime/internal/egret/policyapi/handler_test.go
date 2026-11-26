package policyapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// refusalCase is one upload the route refuses before anything is stored, and the status and code it answers.
type refusalCase struct {
	name      string
	digest    string
	mediaType string
	body      []byte
	status    int
	code      string
}

func refusalCases(t *testing.T, f *routeFixture) []refusalCase {
	t.Helper()
	offered := f.next(t, 2, f.first)
	release := bundleOf(t, string(dsse.PayloadTypeRelease), offered.Payload, f.first)
	shapeless := bundleOf(t, string(dsse.PayloadTypeTrustPolicy), []byte(`{"sequence":2}`), f.first)
	return []refusalCase{
		{"a JSON body", offered.Digest, "application/json", offered.Bundle, http.StatusBadRequest, CodeWrongMediaType},
		{"no media type", offered.Digest, "", offered.Bundle, http.StatusBadRequest, CodeWrongMediaType},
		{
			"a path climbing out", "..%2F..%2Fetc", dsse.BundleMediaType, offered.Bundle, http.StatusBadRequest,
			CodeDigestMismatch,
		},
		{
			"uppercase hex", strings.ToUpper(offered.Digest), dsse.BundleMediaType, offered.Bundle,
			http.StatusBadRequest, CodeDigestMismatch,
		},
		{
			"a body that is not a bundle", offered.Digest, dsse.BundleMediaType, []byte("{"), http.StatusBadRequest,
			CodeBadBundle,
		},
		{"a release bundle", offered.Digest, dsse.BundleMediaType, release, http.StatusBadRequest, CodeBadBundle},
		{
			"a policy out of shape", chain.DigestOf([]byte(`{"sequence":2}`)), dsse.BundleMediaType, shapeless,
			http.StatusBadRequest, CodeBadBundle,
		},
		{
			"a body over 256 KiB", offered.Digest, dsse.BundleMediaType, make([]byte, chain.PolicyMaxBody+1),
			http.StatusRequestEntityTooLarge, chain.CodeBodyTooLarge,
		},
	}
}

// TestRouteRefusesBeforeStoring proves each malformed upload answers its status and code, and nothing is stored.
//
// @obligation AC-48
func TestRouteRefusesBeforeStoring(t *testing.T) {
	f := newRouteFixture(t, 1, acceptAll)
	for _, c := range refusalCases(t, f) {
		t.Run(c.name, func(t *testing.T) {
			answer := put(f.handler, c.digest, c.mediaType, c.body)
			if code, _, _ := refusalOf(t, answer); answer.Code != c.status || code != c.code {
				t.Fatalf("answered %d %q, want %d %q", answer.Code, code, c.status, c.code)
			}
			if strings.Contains(answer.Body.String(), `"payload"`) {
				t.Fatalf("the refusal echoed the body")
			}
			f.unchanged(t)
		})
	}
}

// TestBodyWithNoLengthStopsAtTheLimit proves a body sent with no length stops at 256 KiB with body-too-large.
func TestBodyWithNoLengthStopsAtTheLimit(t *testing.T) {
	f := newRouteFixture(t, 1, acceptAll)
	body := struct{ io.Reader }{bytes.NewReader(make([]byte, chain.PolicyMaxBody+1))}
	answer := serve(f.handler, f.current.Digest, dsse.BundleMediaType, body)
	if code, _, _ := refusalOf(t, answer); answer.Code != http.StatusRequestEntityTooLarge || code != "body-too-large" {
		t.Fatalf("a body with no length answered %d %q", answer.Code, code)
	}
}

// TestSeventhUploadInAMinuteRefused proves the policy route as served takes 6 uploads a minute from one caller and
// answers the seventh 429 too-many-uploads.
//
// @obligation AC-48
func TestSeventhUploadInAMinuteRefused(t *testing.T) {
	f := newRouteFixture(t, 1, acceptAll)
	clock := fixedClock{now: testNow()}
	handler := Route(Options{Store: f.store, Accept: acceptAll, Clock: clock}, chain.NewLimiter(clock))
	for upload := 1; upload <= chain.UploadsPerMinute; upload++ {
		if answer := put(handler, f.current.Digest, dsse.BundleMediaType, f.current.Bundle); answer.Code != 200 {
			t.Fatalf("upload %d answered %d", upload, answer.Code)
		}
	}
	answer := put(handler, f.current.Digest, dsse.BundleMediaType, f.current.Bundle)
	if code, _, _ := refusalOf(t, answer); answer.Code != http.StatusTooManyRequests || code != "too-many-uploads" {
		t.Fatalf("the seventh upload answered %d %q", answer.Code, code)
	}
}

// TestCIIdentityNeverSendsAPolicy proves a policy signed by the key of a CI identity the current policy lists is
// refused 403 signer-not-trusted: CI identities never sign a policy.
//
// @obligation AC-25
func TestCIIdentityNeverSendsAPolicy(t *testing.T) {
	f := newRouteFixture(t, 1, acceptAll)
	ci := newTestKey(t)
	policy := policyOfKeys(1, "", f.first, f.second)
	policy.CIIdentities = []contract.TrustPolicyCIIdentitiesItem{ciIdentity(ci)}
	f.current = signedPolicy(t, policy, f.first)
	f.store.history = []chain.Signed{f.current}
	offered := f.next(t, 2, ci)
	answer := put(f.handler, offered.Digest, dsse.BundleMediaType, offered.Bundle)
	if code, _, _ := refusalOf(t, answer); answer.Code != http.StatusForbidden || code != CodeSignerNotTrusted {
		t.Fatalf("a CI-signed policy answered %d %q", answer.Code, code)
	}
	f.unchanged(t)
}

func ciIdentity(key testKey) contract.TrustPolicyCIIdentitiesItem {
	id := contract.Digest(key.id)
	return contract.TrustPolicyCIIdentitiesItem{
		Provider: "bitbucket", Issuer: "https://api.bitbucket.org/2.0/workspaces/acme/pipelines-config/identity/oidc",
		Signing: "key", PublicKey: &key.spki, KeyID: &id, Scope: []string{chain.ScopeTest}, Label: "CI, main",
		AddedAt: "2026-11-26T09:12:00Z",
		Claims: map[string]json.RawMessage{
			"repositoryUuid": json.RawMessage(`"{7f3c1a2b-0d4e-4f5a-9b8c-1d2e3f4a5b6c}"`),
			"workspaceUuid":  json.RawMessage(`"{1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d}"`),
			"branchName":     json.RawMessage(`"main"`),
		},
	}
}

// TestSignerRefusals proves a server with no policy yet, and a changed signature by a listed key, are refused 403.
func TestSignerRefusals(t *testing.T) {
	f := newRouteFixture(t, 1, acceptAll)
	offered := f.next(t, 2, newTestKey(t))
	var bundle map[string]any
	_ = json.Unmarshal(offered.Bundle, &bundle)
	envelope, _ := bundle["dsseEnvelope"].(map[string]any)
	signatures, _ := envelope["signatures"].([]any)
	signatures[0].(map[string]any)["keyid"] = f.first.id
	changed, _ := json.Marshal(bundle)
	answer := put(f.handler, offered.Digest, dsse.BundleMediaType, changed)
	if code, _, _ := refusalOf(t, answer); code != CodeSignerNotTrusted {
		t.Fatalf("a changed signature answered %q", code)
	}
	f.store.history = nil
	answer = put(f.handler, offered.Digest, dsse.BundleMediaType, offered.Bundle)
	if code, _, _ := refusalOf(t, answer); answer.Code != http.StatusForbidden || code != CodeSignerNotTrusted {
		t.Fatalf("a server with no policy answered %d %q", answer.Code, code)
	}
	if history, _ := f.store.History(); len(history) != 0 {
		t.Fatalf("a server with no policy stored one over the route")
	}
}

// TestStoreFailureAnswersStateNotWritable proves a store that cannot read or write answers 500 state-not-writable.
func TestStoreFailureAnswersStateNotWritable(t *testing.T) {
	for _, broken := range []func(*memoryStore){
		func(m *memoryStore) { m.failRead = errors.New("disk gone") },
		func(m *memoryStore) { m.failAdd = errors.New("disk full") },
	} {
		f := newRouteFixture(t, 1, acceptAll)
		broken(f.store)
		offered := f.next(t, 2, f.first)
		answer := put(f.handler, offered.Digest, dsse.BundleMediaType, offered.Bundle)
		code, sentence, _ := refusalOf(t, answer)
		if answer.Code != http.StatusInternalServerError || code != chain.CodeStateNotWritable || sentence == "" {
			t.Fatalf("a broken store answered %d %q", answer.Code, code)
		}
	}
}

// TestUnreadableCurrentPolicyRefuses proves a stored current policy that no longer reads refuses every upload.
func TestUnreadableCurrentPolicyRefuses(t *testing.T) {
	f := newRouteFixture(t, 1, acceptAll)
	f.store.history = []chain.Signed{{Digest: f.current.Digest, Payload: []byte("not json")}}
	offered := f.next(t, 2, f.first)
	if answer := put(f.handler, offered.Digest, dsse.BundleMediaType, offered.Bundle); answer.Code != 500 {
		t.Fatalf("an unreadable current policy answered %d", answer.Code)
	}
}

// TestBrokenBodyAndAuditStillAnswer proves a body that breaks mid-read is bad-bundle, and an audit log that cannot
// write does not change the answer.
func TestBrokenBodyAndAuditStillAnswer(t *testing.T) {
	store := &memoryStore{}
	audit := &chain.AuditLog{W: failingWriter{}}
	opts := Options{Store: store, Accept: acceptAll, Clock: fixedClock{now: testNow()}, Audit: audit}
	answer := serve(NewHandler(opts), chain.DigestOf(nil), dsse.BundleMediaType, failingReader{})
	if code, _, _ := refusalOf(t, answer); answer.Code != http.StatusBadRequest || code != CodeBadBundle {
		t.Fatalf("a broken body answered %d %q", answer.Code, code)
	}
}

// failingReader breaks on the first read.
type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("connection reset") }

// TestOneSignerIsLimitedWhateverItsAddress proves the policy route counts uploads per signing key once their
// signatures verified: with the per-address limit set high, the seventh policy in a minute signed by one key is 429
// too-many-uploads, and a stranger's uploads under no trusted key never use up that key's allowance.
func TestOneSignerIsLimitedWhateverItsAddress(t *testing.T) {
	f := newRouteFixture(t, 1, refuseAll)
	stranger := newTestKey(t)
	for range chain.UploadsPerMinute + 1 {
		if code := f.send(f.next(t, 2, stranger)); code != http.StatusForbidden {
			t.Fatalf("a stranger's upload answered %d", code)
		}
	}
	for upload := 1; upload <= chain.UploadsPerMinute; upload++ {
		if code := f.send(f.next(t, 2, f.first)); code != http.StatusConflict {
			t.Fatalf("upload %d answered %d", upload, code)
		}
	}
	answer := put(f.handler, f.next(t, 2, f.first).Digest, dsse.BundleMediaType, f.next(t, 2, f.first).Bundle)
	if code, _, _ := refusalOf(t, answer); answer.Code != http.StatusTooManyRequests || code != chain.CodeTooManyUploads {
		t.Fatalf("the seventh upload by one signer answered %d %q", answer.Code, code)
	}
}

func refuseAll(chain.Signed, chain.Signed, time.Time) error {
	return chain.Refuse("policy-signatures-short")
}
