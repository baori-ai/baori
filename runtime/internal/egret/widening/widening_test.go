package widening

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/pages"
	"github.com/baori-ai/baori/runtime/internal/egret/passkey"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/seams/seamstest"
)

const (
	personA       = "01M8A2B3C4D5E6F7G8H9J0K1M2"
	docOld        = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	exampleDomain = "example.test"
	docNew        = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
)

func policyWith(doc string, domains []string, limits *contract.TrustPolicyLimits, envs ...string) contract.TrustPolicy {
	p := contract.TrustPolicy{Limits: limits, Environments: map[string]contract.TrustPolicyEnvironmentsValue{}}
	for _, name := range append([]string{"staging"}, envs...) {
		p.Environments[name] = contract.TrustPolicyEnvironmentsValue{Reach: contract.TrustPolicyEnvironmentsValueReach{
			PeopleDocument: contract.Digest(doc), Domains: domains,
		}}
	}
	return p
}

func peopleStore(t *testing.T) *seams.FakePeopleStore {
	t.Helper()
	store := &seams.FakePeopleStore{}
	for digest, people := range map[string][]string{
		docOld: {"qa@example.test"},
		docNew: {"qa@example.test", "<b>new@example.test</b>"},
	} {
		if err := store.Put(context.Background(), seams.PeopleDocument{Digest: digest, People: people}); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

func runs(n int64) *int64 { return &n }

// @obligation UE-26
// TestUE26OfReadsWhatAChangeWidens proves people, domains and environments added and limits raised are each a
// widening, and a change that adds none is not.
func TestUE26OfReadsWhatAChangeWidens(t *testing.T) {
	ctx := context.Background()
	people := peopleStore(t)
	for name, c := range widenCases() {
		w, widens, err := Of(ctx, basePolicy(), c.next, people)
		if err != nil || widens != c.want || !c.check(w) {
			t.Fatalf("%s: got %+v, %v, %v, want widens %v", name, w, widens, err, c.want)
		}
	}
}

// @obligation UE-26
// TestUE26SettingALimitIsNotRaisingIt proves limits set where there were none are not a widening.
func TestUE26SettingALimitIsNotRaisingIt(t *testing.T) {
	ctx := context.Background()
	people := peopleStore(t)
	limited := policyWith(docOld, nil, &contract.TrustPolicyLimits{MaxEnvironments: 9, MaxRunsPerDay: runs(1)})
	if _, widens, _ := Of(ctx, policyWith(docOld, nil, nil), limited, people); widens {
		t.Fatal("got limits set where there were none counted as raised")
	}
	before := policyWith(docOld, nil, &contract.TrustPolicyLimits{MaxEnvironments: 3})
	after := policyWith(docOld, nil, &contract.TrustPolicyLimits{MaxEnvironments: 3, MaxRunsPerDay: runs(5)})
	if _, widens, _ := Of(ctx, before, after, people); widens {
		t.Fatal("got a runs limit set where there was none counted as raised")
	}
}

func basePolicy() contract.TrustPolicy {
	return policyWith(docOld, []string{exampleDomain},
		&contract.TrustPolicyLimits{MaxEnvironments: 3, MaxRunsPerDay: runs(100)})
}

type widenCase struct {
	next  contract.TrustPolicy
	check func(seams.Widening) bool
	want  bool
}

func widenCases() map[string]widenCase {
	limits := basePolicy().Limits
	domains := []string{exampleDomain}
	withLimits := func(l *contract.TrustPolicyLimits) contract.TrustPolicy { return policyWith(docOld, domains, l) }
	raised := func(w seams.Widening) bool { return w.LimitsRaised }
	return map[string]widenCase{
		"nothing": {basePolicy(), func(seams.Widening) bool { return true }, false},
		"people": {
			policyWith(docNew, domains, limits), func(w seams.Widening) bool { return w.PeopleAdded == 1 }, true,
		},
		"domain": {
			policyWith(docOld, []string{exampleDomain, "Partner.example.test"}, limits),
			func(w seams.Widening) bool {
				return len(w.DomainsAdded) == 1 && w.DomainsAdded[0] == "partner.example.test"
			}, true,
		},
		"environment": {
			policyWith(docOld, domains, limits, "qa"),
			func(w seams.Widening) bool { return len(w.EnvironmentsAdded) == 1 }, true,
		},
		"no limits": {withLimits(nil), raised, true},
		"more runs": {
			withLimits(&contract.TrustPolicyLimits{MaxEnvironments: 3, MaxRunsPerDay: runs(200)}), raised, true,
		},
		"runs unlimited": {withLimits(&contract.TrustPolicyLimits{MaxEnvironments: 3}), raised, true},
		"fewer runs": {
			withLimits(&contract.TrustPolicyLimits{MaxEnvironments: 2, MaxRunsPerDay: runs(50)}),
			func(w seams.Widening) bool { return !w.LimitsRaised }, false,
		},
	}
}

// @obligation UE-26
// TestUE26AnUnknownPeopleListCountsAsAWidening proves a new people document the server does not hold, or a server
// with no people store, holds the change, while a store that fails is an error.
func TestUE26AnUnknownPeopleListCountsAsAWidening(t *testing.T) {
	ctx := context.Background()
	base := policyWith(docOld, nil, nil)
	unknown := policyWith("sha256:3333333333333333333333333333333333333333333333333333333333333333", nil, nil)
	if _, widens, err := Of(ctx, base, unknown, peopleStore(t)); !widens || err != nil {
		t.Fatalf("got %v, %v, want an unknown document held", widens, err)
	}
	if _, widens, err := Of(ctx, base, policyWith(docNew, nil, nil), nil); !widens || err != nil {
		t.Fatalf("got %v, %v, want a change held with no people store", widens, err)
	}
	if _, _, err := Of(ctx, base, policyWith(docNew, nil, nil), failingPeople{}); err == nil {
		t.Fatal("got no error from a people store that fails")
	}
}

type failingPeople struct{}

func (failingPeople) Put(context.Context, seams.PeopleDocument) error { return errors.New("disk") }
func (failingPeople) Get(context.Context, string) (seams.PeopleDocument, error) {
	return seams.PeopleDocument{}, errors.New("disk")
}

// @obligation UE-26
// TestUE26TheStorePassesTheSeamContractAndSurvivesARestart proves the widening store passes the shared contract
// tests and keeps a waiting widening across a reopen.
func TestUE26TheStorePassesTheSeamContractAndSurvivesARestart(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	seamstest.PendingWidenings(t, store, time.Unix(0, 0))
	_ = store.Hold(context.Background(), seams.Widening{Digest: docNew, PeopleAdded: 2})
	again, _ := Open(dir)
	if w, ok, err := again.Waiting(context.Background()); !ok || err != nil || w.PeopleAdded != 2 {
		t.Fatalf("got %+v, %v, %v after a reopen", w, ok, err)
	}
}

// rig is the widening page over a real store, the fake passkey verifier and a policy store holding one policy.
type rig struct {
	t        *testing.T
	store    *Store
	passkeys *seams.FakePasskeyVerifier
	policies *policies
	applied  []chain.Signed
	applyErr error
	h        http.Handler
	waiting  seams.Widening
}

type policies struct {
	current chain.Signed
	err     error
}

func (p *policies) Current() (chain.Signed, bool, error) {
	return p.current, p.current.Digest != "", p.err
}

func (p *policies) Accepted(string) (chain.Signed, bool, error) { return chain.Signed{}, false, nil }
func (p *policies) Append(chain.Signed) error                   { return nil }
func (p *policies) History() ([]chain.Signed, error)            { return nil, nil }

type clock struct{ now time.Time }

func (c *clock) Now() time.Time                                   { return c.now }
func (c *clock) Sleep(ctx context.Context, _ time.Duration) error { return ctx.Err() }

func signedOf(t *testing.T, p contract.TrustPolicy) chain.Signed {
	t.Helper()
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return chain.Signed{Digest: chain.DigestOf(raw), Payload: raw}
}

func newRig(t *testing.T) *rig {
	t.Helper()
	c := &clock{now: time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)}
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	before := policyWith(docOld, []string{exampleDomain}, &contract.TrustPolicyLimits{MaxEnvironments: 3})
	after := policyWith(docNew, []string{exampleDomain, "partner.example.test"}, nil, "qa")
	r := &rig{
		t: t, store: store, policies: &policies{current: signedOf(t, before)},
		passkeys: &seams.FakePasskeyVerifier{Now: c.Now, Credentials: map[string]string{"c0ffee": personA}},
	}
	w, _, err := Of(context.Background(), before, after, peopleStore(t))
	if err != nil {
		t.Fatal(err)
	}
	w.Signed = signedOf(t, after)
	w.Digest = w.Signed.Digest
	r.waiting = w
	if err := store.Hold(context.Background(), w); err != nil {
		t.Fatal(err)
	}
	r.h = NewHandler(Options{
		Widenings: store, Passkeys: r.passkeys, Policies: r.policies, People: peopleStore(t),
		Now: c.Now, Limiter: &chain.Limiter{PerMinute: 1000, InFlight: 10, Clock: c},
		Apply: func(_ context.Context, s chain.Signed) error { r.applied = append(r.applied, s); return r.applyErr },
	})
	return r
}

func (r *rig) get(target string) *httptest.ResponseRecorder {
	answer := httptest.NewRecorder()
	r.h.ServeHTTP(answer, httptest.NewRequestWithContext(context.Background(), http.MethodGet, target, nil))
	return answer
}

func (r *rig) post(path string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	answer := httptest.NewRecorder()
	r.h.ServeHTTP(answer, req)
	return answer
}

func (r *rig) answered(purpose seams.Purpose, binding, shown string) url.Values {
	c, _ := r.passkeys.Challenge(context.Background(), purpose, binding)
	id, _ := hex.DecodeString("c0ffee")
	enc := base64.RawURLEncoding.EncodeToString
	return url.Values{
		passkey.FieldDigest: {shown}, passkey.FieldChallenge: {c.ID}, passkey.FieldCredential: {enc(id)},
		passkey.FieldClientData: {enc([]byte("{}"))}, passkey.FieldAuthenticatorData: {enc([]byte("d"))},
		passkey.FieldSignature: {enc(c.Bytes)},
	}
}

func wantPage(t *testing.T, answer *httptest.ResponseRecorder, status int, contains ...string) {
	t.Helper()
	body := answer.Body.String()
	if answer.Code != status || !strings.Contains(body, pages.Footer) {
		t.Fatalf("got %d %s, want %d through the page shell", answer.Code, body, status)
	}
	for _, want := range contains {
		if !strings.Contains(body, want) {
			t.Fatalf("got %s, want %q", body, want)
		}
	}
}

// @obligation UE-26
// @obligation UE-28
// TestUE26ThePageShowsCountsOpenlyAndNamesOnlyAfterAPasskey proves the widening page shows counts and no name, and
// the before and after with the added people, escaped, only after a passkey check of purpose show.
func TestUE26ThePageShowsCountsOpenlyAndNamesOnlyAfterAPasskey(t *testing.T) {
	r := newRig(t)
	path := "/_baori/v1/widening/" + r.waiting.Digest
	page := r.get(path)
	wantPage(t, page, http.StatusOK, "People added: 1", "Domains added: 1", "Environments added: 1",
		"Plan limits raised: yes", "See the change", "Confirm the change", "Leave pending")
	if strings.Contains(page.Body.String(), "new@example.test") || strings.Contains(page.Body.String(), "partner") {
		t.Fatal("got a name or domain before the passkey check")
	}
	wantPage(t, r.post(path+"/show", url.Values{passkey.FieldDigest: {r.waiting.Digest}}), http.StatusBadRequest,
		`data-code="passkey-refused"`)
	shown := r.post(path+"/show", r.answered(seams.PurposeShow, r.waiting.Digest, r.waiting.Digest))
	wantPage(t, shown, http.StatusOK, "Environments added: qa", "Domains added: partner.example.test",
		"Most environments: 3 before, no limit after.", "People added to staging: &lt;b&gt;new@example.test&lt;/b&gt;")
	if len(r.applied) != 0 {
		t.Fatal("got the change applied by a look")
	}
}

// @obligation UE-26
// TestUE26LeavePendingChangesNothing proves "Leave pending" says nothing changed and keeps the widening waiting.
func TestUE26LeavePendingChangesNothing(t *testing.T) {
	r := newRig(t)
	wantPage(t, r.get("/_baori/v1/widening/"+r.waiting.Digest+"?left=pending"), http.StatusOK, "Nothing changed.")
	if _, ok, _ := r.store.Waiting(context.Background()); !ok || len(r.applied) != 0 {
		t.Fatal("got the widening gone or applied")
	}
}

// @obligation UE-26
// TestUE26ConfirmingTakesTheWideningOnce proves a passkey confirmation bound to the digest applies the change once,
// and a second confirmation is widening-not-waiting.
func TestUE26ConfirmingTakesTheWideningOnce(t *testing.T) {
	r := newRig(t)
	path := "/_baori/v1/widening/" + r.waiting.Digest
	wantPage(t, r.post(path, r.answered(seams.PurposeWidening, r.waiting.Digest, r.waiting.Digest)), http.StatusOK,
		"Change confirmed")
	wantPage(t, r.post(path, r.answered(seams.PurposeWidening, r.waiting.Digest, r.waiting.Digest)),
		http.StatusConflict, `data-code="widening-not-waiting"`)
	if len(r.applied) != 1 || r.applied[0].Digest != r.waiting.Digest {
		t.Fatalf("got %d applied, want one", len(r.applied))
	}
}

// @obligation UE-26
// TestUE26ACrossSiteFormOrAWrongBindingChangesNothing proves AC-56 on the widening page: a form with no passkey, a
// passkey bound to another digest, a form whose digest differs and a path that is not a digest change nothing.
func TestUE26ACrossSiteFormOrAWrongBindingChangesNothing(t *testing.T) {
	r := newRig(t)
	path := "/_baori/v1/widening/" + r.waiting.Digest
	wantPage(t, r.post(path, url.Values{passkey.FieldDigest: {r.waiting.Digest}}), http.StatusBadRequest,
		`data-code="passkey-refused"`)
	wantPage(t, r.post(path, r.answered(seams.PurposeWidening, docOld, r.waiting.Digest)), http.StatusBadRequest,
		`data-code="passkey-refused"`)
	wantPage(t, r.post(path, r.answered(seams.PurposeWidening, r.waiting.Digest, docOld)), http.StatusBadRequest,
		`data-code="digest-mismatch"`)
	wantPage(t, r.get("/_baori/v1/widening/nope"), http.StatusBadRequest, `data-code="digest-mismatch"`)
	wantPage(t, r.get("/_baori/v1/widening/"+docOld), http.StatusConflict, `data-code="widening-not-waiting"`)
	if len(r.applied) != 0 {
		t.Fatal("got the change applied")
	}
}

// TestFailuresAnswerTheirPages proves an apply the chain refuses, a policy in force that cannot be read, a store that
// cannot be read, a form that does not parse and one over the limit each answer a page.
func TestFailuresAnswerTheirPages(t *testing.T) {
	r := newRig(t)
	path := "/_baori/v1/widening/" + r.waiting.Digest
	r.policies.err = errors.New("disk")
	wantPage(t, r.post(path+"/show", r.answered(seams.PurposeShow, r.waiting.Digest, r.waiting.Digest)), 500)
	r.policies.err = nil
	r.policies.current.Payload = []byte("{")
	wantPage(t, r.post(path+"/show", r.answered(seams.PurposeShow, r.waiting.Digest, r.waiting.Digest)), 500)
	r.applyErr = chain.Refuse("policy-sequence-skipped")
	wantPage(t, r.post(path, r.answered(seams.PurposeWidening, r.waiting.Digest, r.waiting.Digest)),
		http.StatusConflict, `data-code="policy-sequence-skipped"`)
	bad := httptest.NewRequestWithContext(context.Background(), http.MethodPost, path, strings.NewReader("%zz"))
	bad.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	answer := httptest.NewRecorder()
	r.h.ServeHTTP(answer, bad)
	wantPage(t, answer, http.StatusBadRequest, `data-code="passkey-refused"`)
	long := httptest.NewRequestWithContext(context.Background(), http.MethodPost, path,
		strings.NewReader(strings.Repeat("a", int(chain.PageMaxBody)+1)))
	long.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	long.ContentLength = -1
	answer = httptest.NewRecorder()
	r.h.ServeHTTP(answer, long)
	wantPage(t, answer, http.StatusRequestEntityTooLarge)
}

// TestABrokenStoreRefuses proves a waiting file that cannot be read answers a 500 page and refuses a confirmation,
// and a store that cannot be made or written refuses.
func TestABrokenStoreRefuses(t *testing.T) {
	r := newRig(t)
	path := "/_baori/v1/widening/" + r.waiting.Digest
	_ = os.WriteFile(r.store.path, []byte("{"), 0o600)
	wantPage(t, r.get(path), 500)
	if _, err := r.store.Confirm(context.Background(), r.waiting.Digest, personA); err == nil {
		t.Fatal("got a broken store confirmed")
	}
	file := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(file, nil, 0o600)
	if _, err := Open(file); err == nil {
		t.Fatal("got a store under a file")
	}
	gone := &Store{path: filepath.Join(t.TempDir(), "missing", waitingFile)}
	if err := gone.Hold(context.Background(), r.waiting); err == nil {
		t.Fatal("got a hold into a folder that is gone")
	}
}

// TestDetailWithoutPeopleOrLimits proves the detail says a people list is not here yet with no people store or no
// document, and leaves out the limits when neither policy has any.
func TestDetailWithoutPeopleOrLimits(t *testing.T) {
	h := handler{opts: Options{}}
	if got := h.added(context.Background(), "staging", docOld, docNew); !got.Missing {
		t.Fatal("got names with no people store")
	}
	h.opts.People = &seams.FakePeopleStore{}
	if got := h.added(context.Background(), "staging", docOld, docNew); !got.Missing {
		t.Fatal("got names with no document")
	}
	if lines := limitLines(nil, nil); lines != nil {
		t.Fatalf("got %v, want no limit lines", lines)
	}
	r := newRig(t)
	r.policies.current = chain.Signed{}
	wantPage(t, r.post("/_baori/v1/widening/"+r.waiting.Digest+"/show",
		r.answered(seams.PurposeShow, r.waiting.Digest, r.waiting.Digest)), 500)
}
