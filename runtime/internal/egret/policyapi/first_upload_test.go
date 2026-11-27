package policyapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// firstUpload is one policy route over an empty store with the install setting, its audit lines and two keys.
type firstUpload struct {
	store         *memoryStore
	audit         *bytes.Buffer
	first, second testKey
}

func newFirstUpload(t *testing.T) *firstUpload {
	t.Helper()
	return &firstUpload{store: &memoryStore{}, audit: &bytes.Buffer{}, first: newTestKey(t), second: newTestKey(t)}
}

// handler is the policy route with FirstDigest set to setting, checked by the test double of the First verifier.
func (f *firstUpload) handler(setting string) http.Handler {
	return NewHandler(Options{
		Store: f.store, Accept: acceptAll, Clock: fixedClock{now: testNow()}, Audit: &chain.AuditLog{W: f.audit},
		First: firstOf, FirstDigest: setting,
	})
}

// policy is a first policy listing both keys, signed by the first.
func (f *firstUpload) policy(t *testing.T) chain.Signed {
	t.Helper()
	return signedPolicy(t, policyOfKeys(1, "", f.first, f.second), f.first)
}

// wantRefused fails unless the answer is the status and code with its sentence and nothing more is stored.
func (f *firstUpload) wantRefused(t *testing.T, answer *httptest.ResponseRecorder, status int, code string,
	stored int,
) {
	t.Helper()
	got, sentence, _ := refusalOf(t, answer)
	if answer.Code != status || got != code || sentence != chain.Sentence(code) {
		t.Fatalf("got %d %s %q, want %d %s with its sentence", answer.Code, got, sentence, status, code)
	}
	if history, _ := f.store.History(); len(history) != stored {
		t.Fatalf("got %d policies stored, want %d", len(history), stored)
	}
}

// @obligation AC-3 EF-06
// TestAC3EF06FirstPolicyRefusedWithoutTheSetting proves a fresh server with no BAORI_TRUST_POLICY_DIGEST refuses
// every first upload with first-policy-no-setting, and one whose setting names another digest refuses it with
// first-policy-digest-mismatch, each with its sentence and nothing stored.
func TestAC3EF06FirstPolicyRefusedWithoutTheSetting(t *testing.T) {
	f := newFirstUpload(t)
	policy := f.policy(t)
	answer := put(f.handler(""), policy.Digest, dsse.BundleMediaType, policy.Bundle)
	f.wantRefused(t, answer, http.StatusForbidden, chain.CodeFirstPolicyNoSetting, 0)
	other := chain.DigestOf([]byte("another policy"))
	answer = put(f.handler(other), policy.Digest, dsse.BundleMediaType, policy.Bundle)
	f.wantRefused(t, answer, http.StatusForbidden, chain.CodeFirstPolicyDigestMismatch, 0)
}

// @obligation AC-3 EF-06
// TestAC3EF06FirstPolicyBodyMustMatchThePath proves a first policy whose body digest differs from the path is refused
// before the setting is read, even when the path names the setting.
func TestAC3EF06FirstPolicyBodyMustMatchThePath(t *testing.T) {
	f := newFirstUpload(t)
	policy := f.policy(t)
	other := signedPolicy(t, policyOfKeys(1, "", f.second, f.first), f.second)
	answer := put(f.handler(policy.Digest), policy.Digest, dsse.BundleMediaType, other.Bundle)
	f.wantRefused(t, answer, http.StatusBadRequest, CodeDigestMismatch, 0)
}

// @obligation AC-3 EF-06
// TestAC3EF06FirstPolicyCheckedByTheFirstVerifier proves a first policy with the right digest is still checked by the
// chain verifier: one signed by a key it does not list is refused with the chain code and nothing stored.
func TestAC3EF06FirstPolicyCheckedByTheFirstVerifier(t *testing.T) {
	f := newFirstUpload(t)
	outsider := newTestKey(t)
	policy := signedPolicy(t, policyOfKeys(1, "", f.first, f.second), outsider)
	answer := put(f.handler(policy.Digest), policy.Digest, dsse.BundleMediaType, policy.Bundle)
	code, _, chainCode := refusalOf(t, answer)
	if answer.Code != http.StatusConflict || code != chain.CodeChainRefused || chainCode != "policy-signer-outside" {
		t.Fatalf("got %d %s %s, want 409 chain-refused policy-signer-outside", answer.Code, code, chainCode)
	}
	if history, _ := f.store.History(); len(history) != 0 {
		t.Fatal("got a refused first policy stored")
	}
}

// @obligation AC-4 EF-06
// @obligation AC-41
// TestAC4EF06FirstPolicyEnrolsOnceAndAuditsIt proves the first policy whose digest equals the path, the body and the
// setting is enrolled 201 with an audit record holding its signer key id, digest and time; the same bytes again
// answer 200 and change nothing; another first policy is refused with first-policy-already-enrolled even when a
// leaked setting names it; and a later signed change follows the normal path with the setting ignored.
func TestAC4EF06FirstPolicyEnrolsOnceAndAuditsIt(t *testing.T) {
	f := newFirstUpload(t)
	policy := f.policy(t)
	handler := f.handler(policy.Digest)
	if answer := put(handler, policy.Digest, dsse.BundleMediaType, policy.Bundle); answer.Code != http.StatusCreated {
		t.Fatalf("got %d %s, want the first policy enrolled", answer.Code, answer.Body.String())
	}
	var record chain.AuditRecord
	if err := json.Unmarshal(f.audit.Bytes(), &record); err != nil || record.Digest != policy.Digest ||
		record.KeyID != f.first.id || !record.At.Equal(testNow()) || record.Event != chain.EventPolicyAccepted {
		t.Fatalf("got audit %q, want the enrolment with signer, digest and time: %v", f.audit.String(), err)
	}
	if answer := put(handler, policy.Digest, dsse.BundleMediaType, policy.Bundle); answer.Code != http.StatusOK {
		t.Fatalf("got %d for the same bytes, want 200 no change", answer.Code)
	}
	other := signedPolicy(t, policyOfKeys(1, "", f.second, f.first), f.second)
	answer := put(f.handler(other.Digest), other.Digest, dsse.BundleMediaType, other.Bundle)
	f.wantRefused(t, answer, http.StatusConflict, chain.CodeFirstPolicyAlreadyEnrolled, 1)
	next := signedPolicy(t, policyOfKeys(2, policy.Digest, f.first, f.second), f.first)
	if answer := put(f.handler(""), next.Digest, dsse.BundleMediaType, next.Bundle); answer.Code != http.StatusCreated {
		t.Fatalf("got %d %s, want the signed change accepted with no setting", answer.Code, answer.Body.String())
	}
	if current, _, _ := f.store.Current(); current.Digest != next.Digest {
		t.Fatal("got the signed change not in force")
	}
}
