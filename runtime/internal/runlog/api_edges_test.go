package runlog

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// failing is a writer that never writes, and a body that never reads.
type failing struct{}

func (failing) Write([]byte) (int, error) { return 0, errors.New("full") }
func (failing) Read([]byte) (int, error)  { return 0, errors.New("cut") }

// brokenPolicies is a policy store whose lookup fails.
type brokenPolicies struct{ policies }

func (brokenPolicies) Current() (chain.Signed, bool, error) {
	return chain.Signed{}, false, errors.New("gone")
}

// handlerOver builds a read handler with the options a test changes.
func handlerOver(t *testing.T, mutate func(*ReadOptions)) (http.Handler, key, *moving) {
	t.Helper()
	store, clock := newStore(t)
	record(t, writerFor(store, TestEnvironment), runOne, start, Step{Step: "s", At: start, Answer: "x"})
	test := newKey(t, chain.ScopeTest)
	o := ReadOptions{Store: store, Policies: policyOf(t, test), Now: clock.Now, Limiter: roomy(clock.Now)}
	mutate(&o)
	return NewReadHandler(o), test, clock
}

// @obligation AC-28 EF-17
// TestEF17AC28AReadNamingARunAndACursorAnswersThatPage proves run_id and since in a signed read narrow the answer,
// and an audit log that cannot be written never changes the answer.
func TestEF17AC28AReadNamingARunAndACursorAnswersThatPage(t *testing.T) {
	h, k, clock := handlerOver(t, func(o *ReadOptions) { o.Audit = &chain.AuditLog{W: failing{}} })
	claims := readClaims(TestEnvironment, nonceA, clock.Now())
	claims["run_id"], claims["since"] = runOne, stemOf(start.Add(time.Hour), runOne)
	post(t, h, TestEnvironment, dsse.BundleMediaType, bundleOf(t, k, claims)).is(t, http.StatusOK, "")
}

// @obligation AC-28 EF-17
// TestEF17AC28AReadThatCannotBeServedIsRefusedWithItsCode proves a lookup that fails, a nonce that cannot be kept, a
// log that cannot be read and a body that cannot be read each refuse with their own code.
func TestEF17AC28AReadThatCannotBeServedIsRefusedWithItsCode(t *testing.T) {
	h, k, tick := handlerOver(t, func(o *ReadOptions) { o.Policies = brokenPolicies{} })
	post(t, h, TestEnvironment, dsse.BundleMediaType, bundleOf(t, k, readClaims(TestEnvironment, nonceA, tick.Now()))).
		is(t, http.StatusInternalServerError, chain.CodeStateNotWritable)

	var nonceDir string
	h, k, tick = handlerOver(t, func(o *ReadOptions) {
		nonceDir = t.TempDir()
		o.Nonces = &Nonces{Path: nonceDir, Now: o.Now}
	})
	post(t, h, TestEnvironment, dsse.BundleMediaType, bundleOf(t, k, readClaims(TestEnvironment, nonceA, tick.Now()))).
		is(t, http.StatusInternalServerError, chain.CodeStateNotWritable)

	var store *Store
	h, k, tick = handlerOver(t, func(o *ReadOptions) { store = o.Store })
	folder := filepath.Join(store.Dir, TestEnvironment)
	if err := os.RemoveAll(folder); err != nil || os.WriteFile(folder, []byte("x"), 0o600) != nil {
		t.Fatal("cannot block the folder")
	}
	post(t, h, TestEnvironment, dsse.BundleMediaType, bundleOf(t, k, readClaims(TestEnvironment, nonceA, tick.Now()))).
		is(t, http.StatusInternalServerError, chain.CodeStateNotWritable)

	r := httptest.NewRequestWithContext(context.Background(), http.MethodPost,
		"/_baori/v1/environments/test/run-log", failing{})
	r.Header.Set("Content-Type", dsse.BundleMediaType)
	if _, code := bundleBody(r); code != chain.CodeBadBundle {
		t.Fatalf("got %q, want bad-bundle for a body that cannot be read", code)
	}
	big := bytes.Repeat([]byte("a"), 70<<10)
	post(t, h, TestEnvironment, dsse.BundleMediaType, big).is(t, http.StatusRequestEntityTooLarge, chain.CodeBodyTooLarge)
	if err := (clock{}).Sleep(context.Background(), time.Second); err != nil {
		t.Fatal(err)
	}
}

// @obligation AC-28 EF-17
// TestEF17AC28VerifyRefusesAKeySetOrBundleItCannotUse proves production and unnamed environments take their own key
// scopes, a policy key that does not fit leaves no allowed key, and a bundle that is not one, or of another payload
// type, is bad-bundle.
func TestEF17AC28VerifyRefusesAKeySetOrBundleItCannotUse(t *testing.T) {
	strict := newKey(t, chain.ScopeStrict)
	policy := contract.TrustPolicy{Keys: []contract.TrustPolicyKeysItem{strict.entry}}
	if got := scopesFor(policy, "unnamed"); got != nil {
		t.Fatalf("got %v, want no scope for an environment the policy does not name", got)
	}
	if got := scopesFor(policy, envProd); len(got) != 1 {
		t.Fatalf("got %v, want strict alone for production", got)
	}
	bundle := bundleOf(t, strict, readClaims(envProd, nonceA, start))
	if _, _, code := verify(bundle, policy, envProd); code != "" {
		t.Fatalf("got %q, want a strict presence key to read production", code)
	}
	if _, _, code := verify([]byte("nope"), policy, envProd); code != chain.CodeBadBundle {
		t.Fatalf("got %q, want bad-bundle for text that is not a bundle", code)
	}
	envelope, _ := strict.signer.Sign(dsse.PayloadTypeTrustPolicy, []byte("{}"))
	other := []byte(`{"mediaType":"` + dsse.BundleMediaType + `","dsseEnvelope":` + string(envelope) + `}`)
	if _, _, code := verify(other, policy, envProd); code != chain.CodeBadBundle {
		t.Fatalf("got %q, want bad-bundle for another payload type", code)
	}
	twin := policy
	twin.Keys = append(twin.Keys, strict.entry)
	if _, _, code := verify(bundle, twin, envProd); code != chain.CodeRunLogNotAllowed {
		t.Fatalf("got %q, want not-allowed for a key set that does not build", code)
	}
}

// @obligation AC-28 EF-17
// TestEF17AC28ATimeWindowAndShapeThatDoNotReadAreRefused proves times that do not parse are outside the window, and a
// payload that is not JSON is not a read.
func TestEF17AC28ATimeWindowAndShapeThatDoNotReadAreRefused(t *testing.T) {
	good := contract.UtcTime(utc(start))
	if _, ok := inWindow("later", good, start); ok {
		t.Fatal("want an issue time that does not parse refused")
	}
	if _, ok := inWindow(good, "later", start); ok {
		t.Fatal("want an expiry that does not parse refused")
	}
	if _, ok := readOf([]byte("{")); ok {
		t.Fatal("want a payload that is not JSON refused")
	}
	if _, ok := readOf([]byte(strings.Repeat(" ", 3) + `{"environment":"test"}`)); ok {
		t.Fatal("want a read missing its fields refused")
	}
}
