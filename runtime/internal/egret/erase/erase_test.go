package erase_test

import (
	"bytes"
	"context"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/erase"
)

// fixture is an erase route over a policy with a test key and a presence key, two parts and a holder.
type fixture struct {
	handler  http.Handler
	test     key
	presence key
	outsider key
	audit    *bytes.Buffer
	runs     int
	failing  int
	seen     erase.Target
	now      time.Time
}

func newFixture(t *testing.T, o erase.Options) *fixture {
	t.Helper()
	f := &fixture{
		test: newKey(t, chain.ScopeTest), presence: newKey(t, chain.ScopeStrict), outsider: newKey(t, chain.ScopeStrict),
		audit: &bytes.Buffer{}, now: start(),
	}
	o.Policies = policyOf(t, f.test, f.presence)
	o.Audit = &chain.AuditLog{W: f.audit}
	o.Now = func() time.Time { return f.now }
	o.Limiter = chain.NewLimiter(testClock{f: f})
	o.Limiter.PerMinute = 100
	if o.Salt == nil {
		o.Salt = []byte("fake-erase-salt")
	}
	if o.Parts == nil {
		o.Parts = []erase.Part{
			countingPart{name: runLogs, removed: 2, runs: &f.runs, seen: &f.seen},
			countingPart{name: "held_messages", fail: true, runs: &f.failing, seen: &f.seen},
		}
	}
	if o.Holders == nil {
		o.Holders = []erase.Holder{releases{}}
	}
	if o.Subjects == nil {
		o.Subjects = registry{}
	}
	f.handler = erase.NewHandler(o)
	return f
}

// testClock is the fixture's clock as the limiter reads it.
type testClock struct{ f *fixture }

func (c testClock) Now() time.Time { return c.f.now }

func (testClock) Sleep(context.Context, time.Duration) error { return nil }

// @obligation AC-65 PI-14
// TestAC65AnUnsignedWronglySignedOrReplayedEraseIsRefusedWithAStableCode sends each refusal the route knows and
// checks its status and code, and that nothing was erased.
func TestAC65AnUnsignedWronglySignedOrReplayedEraseIsRefusedWithAStableCode(t *testing.T) {
	f := newFixture(t, erase.Options{})
	valid := bundleOf(t, f.test, requestOf(staging, nonceA, f.now))
	cases := []struct {
		name, environment, scope, media string
		body                            []byte
		status                          int
		code                            string
	}{
		{"plain json", staging, erase.ScopeCase, "application/json", []byte(`{}`), 403, erase.CodeUnsigned},
		{"no signature", staging, erase.ScopeCase, dsse.BundleMediaType, unsignedBundle(t), 403, erase.CodeUnsigned},
		{"changed bytes", staging, erase.ScopeCase, dsse.BundleMediaType, tampered(t, valid), 403, erase.CodeUnsigned},
		{
			"key outside the policy", staging, erase.ScopeCase, dsse.BundleMediaType,
			bundleOf(t, f.outsider, requestOf(staging, nonceA, f.now)), 403, erase.CodeNotAllowed,
		},
		{
			"test key on production", production, erase.ScopeSubject, dsse.BundleMediaType,
			bundleOf(t, f.test, subjectRequestOf(production, nonceA, f.now)), 403, erase.CodeNotAllowed,
		},
		{"another environment", "bank-sandbox", erase.ScopeCase, dsse.BundleMediaType, valid, 403, erase.CodeNotAllowed},
		{
			"too old", staging, erase.ScopeCase, dsse.BundleMediaType,
			bundleOf(t, f.test, requestOf(staging, nonceA, f.now.Add(-6*time.Minute))), 409, erase.CodeExpired,
		},
		{"bad scope", staging, "everything", dsse.BundleMediaType, valid, 400, erase.CodeBadScope},
		{"path scope not the request's", staging, erase.ScopeSubject, dsse.BundleMediaType, valid, 400, erase.CodeBadScope},
		{
			"nonce too long for a reference", staging, "", dsse.BundleMediaType,
			bundleOf(t, f.test, requestOf(staging, strings.Repeat("n", 126), f.now)), 400, chain.CodeBadBundle,
		},
		{"wrong media", staging, erase.ScopeCase, "text/plain", valid, 400, chain.CodeWrongMediaType},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			post(t, f.handler, c.environment, c.scope, c.media, c.body).is(t, c.status, c.code)
		})
	}
	if f.runs != 0 {
		t.Fatalf("a refused request erased %d times", f.runs)
	}
}

// @obligation AC-65 PI-14
// TestAC65AnotherRequestWithAUsedNonceIsAReplay: after one erase, a second request reusing its nonce is refused and
// audited, and nothing runs again.
func TestAC65AnotherRequestWithAUsedNonceIsAReplay(t *testing.T) {
	f := newFixture(t, erase.Options{})
	valid := bundleOf(t, f.test, requestOf(staging, nonceA, f.now))
	post(t, f.handler, staging, erase.ScopeCase, dsse.BundleMediaType, valid).is(t, http.StatusCreated, "")
	replay := requestOf(staging, nonceA, f.now)
	replay["case_fingerprint"] = "sha256:4444444444444444444444444444444444444444444444444444444444444444"
	post(t, f.handler, staging, erase.ScopeCase, dsse.BundleMediaType, bundleOf(t, f.test, replay)).
		is(t, http.StatusConflict, erase.CodeReplay)
	if f.runs != 1 || !strings.Contains(f.audit.String(), `"code":"erase-replay"`) {
		t.Fatalf("after a replay the part ran %d times; audit %s", f.runs, f.audit)
	}
}

// @obligation AC-65 PI-14
// TestAC65AServerWithNoSaltErasesNothing fails closed: with no salt a receipt could name the subject.
func TestAC65AServerWithNoSaltErasesNothing(t *testing.T) {
	f := newFixture(t, erase.Options{Salt: []byte{}})
	post(t, f.handler, staging, erase.ScopeCase, dsse.BundleMediaType,
		bundleOf(t, f.test, requestOf(staging, nonceA, f.now))).is(t, http.StatusServiceUnavailable, erase.CodeNotReady)
	if f.runs != 0 || erase.Sentence(erase.CodeNotReady) == "" || len(erase.Codes()) != 6 {
		t.Fatalf("a server with no salt erased %d times", f.runs)
	}
}

// @obligation AC-66 PI-14
// TestAC66ASignedEraseWritesTheChainEventAndReportsRemovedAndNotRemoved erases a subject on production with a
// presence key: every part runs, the failing one is listed with a next step, the copies still held are listed, the
// erase-request event is written and the same request again answers the same receipt without erasing again.
func TestAC66ASignedEraseWritesTheChainEventAndReportsRemovedAndNotRemoved(t *testing.T) {
	f := newFixture(t, erase.Options{})
	bundle := bundleOf(t, f.presence, subjectRequestOf(production, nonceA, f.now))
	first := post(t, f.handler, production, erase.ScopeSubject, dsse.BundleMediaType, bundle)
	first.is(t, http.StatusCreated, "")
	reportsRemovedAndNot(t, f, first)
	if !strings.Contains(f.audit.String(), `"event":"`+chain.EventEraseRequest+`"`) ||
		!strings.Contains(f.audit.String(), first.receipt.RequestRef) {
		t.Fatalf("the audit log holds no erase-request event naming the request: %s", f.audit)
	}
	f.now = f.now.Add(time.Minute)
	again := post(t, f.handler, production, erase.ScopeSubject, dsse.BundleMediaType, bundle)
	again.is(t, http.StatusOK, "")
	if !bytes.Equal(again.body, first.body) || f.runs != 1 {
		t.Fatalf("a double submit gave %s and ran the parts %d times", again.body, f.runs)
	}
	f.now = f.now.Add(time.Hour)
	post(t, f.handler, production, erase.ScopeSubject, dsse.BundleMediaType, bundle).
		is(t, http.StatusConflict, erase.CodeExpired)
}

// @obligation AC-66 PI-14
// TestAC66ATestKeyErasesATestEnvironmentAndRecordsSurviveARestart keeps its records in a file: a new handler over the
// same file answers the same receipt and still refuses a replay.
func TestAC66ATestKeyErasesATestEnvironmentAndRecordsSurviveARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "erase", "records.json")
	f := newFixture(t, erase.Options{Records: &erase.Records{Path: path}})
	bundle := bundleOf(t, f.test, requestOf(staging, nonceA, f.now))
	first := post(t, f.handler, staging, erase.ScopeCase, dsse.BundleMediaType, bundle)
	first.is(t, http.StatusCreated, "")
	restarted := erase.NewHandler(erase.Options{
		Policies: policyOf(t, f.test, f.presence), Salt: []byte("fake-erase-salt"), Now: func() time.Time { return f.now },
		Records: &erase.Records{Path: path},
	})
	again := post(t, restarted, staging, erase.ScopeCase, dsse.BundleMediaType, bundle)
	again.is(t, http.StatusOK, "")
	if !bytes.Equal(again.body, first.body) {
		t.Fatalf("after a restart the receipt is %s, want %s", again.body, first.body)
	}
	replay := requestOf(staging, nonceA, f.now)
	replay["case_fingerprint"] = "sha256:5555555555555555555555555555555555555555555555555555555555555555"
	post(t, restarted, staging, erase.ScopeCase, dsse.BundleMediaType, bundleOf(t, f.test, replay)).
		is(t, http.StatusConflict, erase.CodeReplay)
}

// @obligation AC-66 PI-14
// TestAC66AHolderThatCannotListErasesNothing: the receipt must name what still holds the target, so a holder that
// cannot list stops the erase before any part runs.
func TestAC66AHolderThatCannotListErasesNothing(t *testing.T) {
	f := newFixture(t, erase.Options{Holders: []erase.Holder{releases{fail: true}}})
	post(t, f.handler, staging, erase.ScopeCase, dsse.BundleMediaType,
		bundleOf(t, f.test, requestOf(staging, nonceA, f.now))).is(t, http.StatusServiceUnavailable, erase.CodeNotReady)
	if f.runs != 0 {
		t.Fatalf("the parts ran %d times though the holder could not list", f.runs)
	}
}

// reportsRemovedAndNot checks the receipt lists what was removed, what was not with its next step, and the copies
// still held, and names the target only by its salted fingerprint.
func reportsRemovedAndNot(t *testing.T, f *fixture, got answered) {
	t.Helper()
	listsParts(t, f, got)
	refs := []string{f.seen.Ref, got.receipt.RequestRef}
	if strings.Contains(string(got.body), subjectID) || f.seen.Subject.ID != subjectID ||
		slices.ContainsFunc(refs, func(ref string) bool { return ref != "er:"+nonceA }) {
		t.Fatalf("the receipt names the subject, or the parts did not get it: %s", got.body)
	}
}

// @obligation AC-66 PI-14
// TestAC66ACaseEraseOnTheBareRouteListsTheErasedCase posts the laptop's shape: no scope in the path, the reference
// er: and the nonce, and the erased case listed so the laptop sweeps its own copy.
func TestAC66ACaseEraseOnTheBareRouteListsTheErasedCase(t *testing.T) {
	runs := 0
	seen := erase.Target{}
	f := newFixture(t, erase.Options{Parts: []erase.Part{
		countingPart{name: "case_files", removed: 1, runs: &runs, seen: &seen},
	}})
	got := post(t, f.handler, staging, "", dsse.BundleMediaType, bundleOf(t, f.test, requestOf(staging, nonceA, f.now)))
	got.is(t, http.StatusCreated, "")
	if got.receipt.RequestRef != "er:"+nonceA || got.receipt.Scope != erase.ScopeCase ||
		len(got.erasedCases) != 1 || got.erasedCases[0] != caseDigest || seen.Fingerprint != caseDigest {
		t.Fatalf("the case erase answered %s", got.body)
	}
}

// listsParts checks the receipt lists the registry's stores, the run logs of both added together and the failed part.
func listsParts(t *testing.T, f *fixture, got answered) {
	t.Helper()
	parts := got.receipt.Parts
	if got.receipt.Scope != erase.ScopeSubject || len(parts) != 3 || parts[0].Erased != 3 || parts[1].Part != runLogs ||
		parts[1].Erased != 3 || f.seen.Digest != registryDigest {
		t.Fatalf("the receipt is %s", got.body)
	}
	if parts[2].Failed != 1 || parts[2].NextStep == nil || len(got.receipt.StillHeld) != 2 {
		t.Fatalf("the receipt is %s", got.body)
	}
}
