package road

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/settings"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// The keys of the config tests' policy: the owner's strict presence key, another person's strict presence key, the
// owner's test-only presence key, the owner's silent strict key, and a key no policy holds.
const (
	keyOwner       = "owner-laptop"
	keyOther       = "other-laptop"
	keyOwnerTest   = "owner-test-laptop"
	keyOwnerSilent = "owner-silent"
	keyStranger    = "stranger"
	personOwner    = "01M9000000000000000000OWNR"
	personOther    = "01M9000000000000000000OTHR"
	prod           = "production"
	agentRefund    = "refund"
	stepRefund     = "issue_refund"
	releaseFixture = "../../../../packages/contract/conformance/release/pass/first-release.json"
	settingKey     = "key"
	rolesWord      = "roles"
	settingType    = "type"
	settingValue   = "value"
)

// configPolicy is the trust policy of the config tests: the four keys and one test environment, staging.
func configPolicy() contract.TrustPolicy {
	key := func(id, person string, presence bool, scope ...string) contract.TrustPolicyKeysItem {
		return contract.TrustPolicyKeysItem{KeyID: contract.Digest(id), Person: person, Presence: presence, Scope: scope}
	}
	policy := trustPolicy()
	policy.Keys = []contract.TrustPolicyKeysItem{
		key(keyOwner, personOwner, true, chain.ScopeStrict), key(keyOther, personOther, true, chain.ScopeStrict),
		key(keyOwnerTest, personOwner, true, chain.ScopeTest), key(keyOwnerSilent, personOwner, false, chain.ScopeStrict),
	}
	return policy
}

// configSigners answers as policyapi.Signers does for the config tests' policy: the key named by the envelope's
// signature signed, and a key the policy does not hold is signer-not-trusted.
func configSigners(_ context.Context, bundle []byte, _ dsse.PayloadType) (seams.SignedBy, error) {
	envelope, err := dsse.EnvelopeOfBundle(bundle)
	if err != nil || len(envelope.Signatures) != 1 || envelope.Signatures[0].KeyID == keyStranger {
		return seams.SignedBy{}, chain.Refuse(chain.CodeSignerNotTrusted)
	}
	return seams.SignedBy{
		KeyIDs: []string{envelope.Signatures[0].KeyID}, Kind: seams.SignerPerson, PolicyDigest: policyDigest,
		Policy: configPolicy(),
	}, nil
}

// owners writes an approvers.json whose owner entry names the owner's person id under the baori-key issuer with the
// operator mark, and whose other entry names the other person without it.
func owners(t *testing.T) settings.Owners {
	t.Helper()
	path := filepath.Join(t.TempDir(), "approvers.json")
	file := map[string]any{"format": 1, "people": map[string]any{
		"olivia": map[string]any{
			rolesWord: []string{}, "channels": map[string]string{}, "operator": true,
			"users": map[string]string{settings.OwnerIssuer: personOwner},
		},
		"sam": map[string]any{
			rolesWord: []string{}, "channels": map[string]string{},
			"users": map[string]string{settings.OwnerIssuer: personOther},
		},
	}}
	raw, _ := json.Marshal(file)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return settings.ApproversOwners(approvers.File{Path: path})
}

// refundCode is the code version settings of the refund agent: 5 euro cents a run, one approver, one host.
func refundCode(t *testing.T) CodeSettings {
	t.Helper()
	payload, err := os.ReadFile(releaseFixture)
	if err != nil {
		t.Fatal(err)
	}
	code, refusal := settings.CodeSettingsOf(payload, agentRefund)
	if refusal != nil {
		t.Fatal(refusal)
	}
	return func(_ context.Context, agent, _ string) (contract.CodeSettings, bool, error) {
		return code, agent == agentRefund, nil
	}
}

// road is one config route over a folder, with what it applied and refused.
type configRoad struct {
	handler http.Handler
	applied *settings.Store
	count   atomic.Int32
	mu      sync.Mutex
	refused []string
}

func newConfigRoad(t *testing.T, dir string) *configRoad {
	t.Helper()
	r := &configRoad{applied: &settings.Store{Dir: dir}}
	h := NewConfigHandler(ConfigOptions{
		Policies: policies{digest: policyDigest}, Signers: configSigners, Code: refundCode(t), Owners: owners(t),
		Sequences: &Sequences{Dir: dir}, Applied: r.applied, Now: clockNow, Limiter: roomy(),
		OnApply: func(settings.Applied) { r.count.Add(1) },
	})
	r.handler = WithOnRefuse(h, func(code, environment string) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.refused = append(r.refused, code+"@"+environment)
	})
	return r
}

// version is a config version of the refund agent: its exact payload bytes.
type version []byte

func (v version) digest() string { return settings.DigestOf(v) }

// configDoc writes a config version for an environment at a sequence, naming a previous digest ("" for none).
func configDoc(t *testing.T, environment string, sequence int64, previous string, values ...map[string]any) version {
	t.Helper()
	doc := map[string]any{
		"schema_version": "1.0.0", "doc_type": "baori.config-version", "config_id": "01M8XC0000000000000000000A",
		"agent": agentRefund, keyEnvironment: environment, "sequence": sequence, "created_at": "2026-12-03T09:00:00Z",
		"made_for": "sha256:" + strings.Repeat("5e", 32), "values": values,
	}
	if values == nil {
		doc["values"] = []any{}
	}
	if previous != "" {
		doc["previous"] = previous
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func runBudget(minor int) map[string]any {
	return map[string]any{
		settingKey: settings.KeyBudgetRun, settingType: "money",
		settingValue: map[string]any{"amount_minor": minor, "currency": "EUR"},
	}
}

func approverRoles(roles ...string) map[string]any {
	return map[string]any{
		settingKey: settings.KeyApprovalRoles, "target": stepRefund, settingType: rolesWord, settingValue: roles,
	}
}

// signedBundle signs a payload as a Sigstore bundle under a key id and payload type.
func signedBundle(t *testing.T, keyID string, pt dsse.PayloadType, payload []byte) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := dsse.NewSigner(keyID, dsse.SchemeECDSAP256SHA256, key)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := signer.Sign(pt, payload)
	if err != nil {
		t.Fatal(err)
	}
	return bundleOf(envelope)
}

// put sends a bundle to the config route of a path environment.
func (r *configRoad) put(t *testing.T, environment string, body []byte, header ...string) sent {
	t.Helper()
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPut,
		"/_baori/v1/environments/"+environment+"/config", bytes.NewReader(body))
	request.Header.Set("Content-Type", bundleType)
	for i := 0; i+1 < len(header); i += 2 {
		request.Header.Set(header[i], header[i+1])
	}
	mux := http.NewServeMux()
	mux.Handle(chain.ConfigPattern, r.handler)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, request)
	raw, _ := io.ReadAll(w.Body)
	out := sent{status: w.Code, header: w.Header(), body: map[string]any{}}
	_ = json.Unmarshal(raw, &out.body)
	out.code, _ = out.body["code"].(string)
	return out
}

// send signs a version under a key and sends it to the route of its environment.
func (r *configRoad) send(t *testing.T, environment, keyID string, v version) sent {
	t.Helper()
	return r.put(t, environment, signedBundle(t, keyID, dsse.PayloadTypeConfigVersion, v))
}

// appliedOK checks a 200 answer of the state wanted, for the version's sequence and digest.
func (s sent) appliedOK(t *testing.T, state string, sequence int64, digest string) {
	t.Helper()
	if s.status != http.StatusOK || s.body["state"] != state || s.body["sequence"] != float64(sequence) ||
		s.body["digest"] != digest || s.header.Get(PolicyDigestHeader) != policyDigest {
		t.Fatalf("got %d %v, want 200 %s at %d %s", s.status, s.body, state, sequence, digest)
	}
	raw, _ := json.Marshal(s.body)
	if !shaped("config-upload", "ConfigAnswer", raw) {
		t.Fatalf("the answer %s is not a ConfigAnswer", raw)
	}
}

// head is the applied version of the refund agent in an environment.
func (r *configRoad) head(t *testing.T, environment string) settings.Applied {
	t.Helper()
	applied, _, err := r.applied.Get(agentRefund, environment)
	if err != nil {
		t.Fatal(err)
	}
	return applied
}

// @obligation AC-10
// A sequence at or below the last applied is refused config-sequence-stale and nothing applies; another environment's
// sequence never counts, and the config stream never touches the desired-state counter.
func TestAC10AStaleSequenceIsRefusedAndEnvironmentsCountApart(t *testing.T) {
	dir := t.TempDir()
	r := newConfigRoad(t, dir)
	v1 := configDoc(t, prod, 1, "", runBudget(500))
	r.send(t, prod, keyOwner, v1).appliedOK(t, "applied", 1, v1.digest())
	v2 := configDoc(t, prod, 2, v1.digest(), runBudget(400))
	r.send(t, prod, keyOther, v2).appliedOK(t, "applied", 2, v2.digest())
	for _, stale := range []version{
		configDoc(t, prod, 2, v1.digest(), runBudget(300)), configDoc(t, prod, 1, "", runBudget(300)),
	} {
		r.send(t, prod, keyOwner, stale).is(t, http.StatusConflict, chain.CodeConfigSequenceStale)
	}
	if head := r.head(t, prod); head.Digest != v2.digest() || r.count.Load() != 2 {
		t.Fatalf("got head %d and %d applies, want version 2 kept", head.Sequence, r.count.Load())
	}
	staging1 := configDoc(t, staging, 1, "", runBudget(300))
	r.send(t, staging, keyOwner, staging1).appliedOK(t, "applied", 1, staging1.digest())
	raw, err := os.ReadFile(filepath.Join(dir, sequencesFile)) //nolint:gosec // the test folder
	if err != nil || !strings.Contains(string(raw), `"config/refund/production":2`) ||
		!strings.Contains(string(raw), `"config/refund/staging":1`) || strings.Contains(string(raw), "desired") {
		t.Fatalf("got %s %v, want one config stream per agent and environment", raw, err)
	}
	again := newConfigRoad(t, dir)
	again.send(t, prod, keyOwner, configDoc(t, prod, 2, v1.digest(), runBudget(300))).
		is(t, http.StatusConflict, chain.CodeConfigSequenceStale)
}

// @obligation AC-11
// The applied version sent again answers already-applied, also when two deliveries arrive at once, and applies once.
func TestAC11AResendAnswersAlreadyAppliedAndAppliesOnce(t *testing.T) {
	r := newConfigRoad(t, t.TempDir())
	v1 := configDoc(t, prod, 1, "", runBudget(500))
	r.send(t, prod, keyOwner, v1).appliedOK(t, "applied", 1, v1.digest())
	r.send(t, prod, keyOwner, v1).appliedOK(t, "already-applied", 1, v1.digest())
	v2 := configDoc(t, prod, 2, v1.digest(), runBudget(400))
	bundle := signedBundle(t, keyOther, dsse.PayloadTypeConfigVersion, v2)
	start := make(chan struct{})
	answers := make([]sent, 2)
	var wait sync.WaitGroup
	for i := range answers {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			answers[i] = r.put(t, prod, bundle)
		}()
	}
	close(start)
	wait.Wait()
	states := map[any]int{}
	for _, answer := range answers {
		if answer.status != http.StatusOK || answer.body["digest"] != v2.digest() {
			t.Fatalf("got %d %v, want 200 for version 2", answer.status, answer.body)
		}
		states[answer.body["state"]]++
	}
	if states["applied"] != 1 || states["already-applied"] != 1 || r.count.Load() != 2 {
		t.Fatalf("got %v and %d applies, want one applied, one already-applied, applied once", states, r.count.Load())
	}
}

// @obligation AC-12
// A widening or unknown change applies only when signed by a strict presence key whose person approvers.json marks
// as the owner; another person, the owner's test-only key or silent key, a token and a claim in the document count
// for nothing; the same non-owner key's narrowing applies.
func TestAC12AWideningNeedsTheOwnersStrictPresenceKey(t *testing.T) {
	r := newConfigRoad(t, t.TempDir())
	v1 := configDoc(t, staging, 1, "", runBudget(500), approverRoles("approver", "finance-lead"))
	for _, key := range []string{keyOther, keyOwnerTest, keyOwnerSilent} {
		r.send(t, staging, key, v1).is(t, http.StatusForbidden, chain.CodeConfigNotOwner)
	}
	bearer := []string{"Authorization", "Bearer owner=true", "X-Baori-Role", "owner"}
	r.put(t, staging, signedBundle(t, keyOther, dsse.PayloadTypeConfigVersion, v1), bearer...).
		is(t, http.StatusForbidden, chain.CodeConfigNotOwner)
	claimed := configDoc(t, staging, 1, "", runBudget(500))
	var doc map[string]any
	_ = json.Unmarshal(claimed, &doc)
	doc["owner_confirmed"] = true
	claimed, _ = json.Marshal(doc)
	r.send(t, staging, keyOther, claimed).is(t, http.StatusBadRequest, chain.CodeConfigInvalid)
	if r.count.Load() != 0 {
		t.Fatal("a version applied without the owner")
	}
	r.send(t, staging, keyOwner, v1).appliedOK(t, "applied", 1, v1.digest())
	narrower := configDoc(t, staging, 2, v1.digest(), runBudget(300), approverRoles("approver"))
	r.send(t, staging, keyOther, narrower).appliedOK(t, "applied", 2, narrower.digest())
	swapped := configDoc(t, staging, 3, narrower.digest(), runBudget(300), approverRoles("support-lead"))
	r.send(t, staging, keyOther, swapped).is(t, http.StatusForbidden, chain.CodeConfigNotOwner)
	r.send(t, staging, keyOwner, swapped).appliedOK(t, "applied", 3, swapped.digest())
}

// @obligation AC-13
// An applied version reaches new runs through the overlay over the road's store, and the code's plan is untouched.
func TestAC13AnAppliedVersionReachesNewRunsThroughTheOverlay(t *testing.T) {
	dir := t.TempDir()
	r := newConfigRoad(t, dir)
	code := &plan.Plan{
		Plan: plan.Version, Agent: agentRefund, Version: "1.0.0",
		Budget: &plan.Budget{Run: &plan.Envelope{Money: &plan.Money{Amount: 0.05, Currency: "EUR"}}},
	}
	overlay := settings.NewOverlay(prod, &settings.Store{Dir: dir})
	before, _ := overlay.Settle(code)
	v1 := configDoc(t, prod, 1, "", runBudget(500))
	r.send(t, prod, keyOwner, v1).appliedOK(t, "applied", 1, v1.digest())
	after, err := overlay.Settle(code)
	if before != nil || err != nil || after.Budget.Run.Money.Amount != 5 || code.Budget.Run.Money.Amount != 0.05 {
		t.Fatalf("got %+v then %+v %v, want the new run at 5 EUR and the code plan kept", before, after, err)
	}
}

// @obligation AC-14
// A well-signed version that names a person or holds a secret is refused config-invalid with the rule that refused it.
func TestAC14AWellSignedVersionWithAPersonOrSecretIsRefused(t *testing.T) {
	r := newConfigRoad(t, t.TempDir())
	person := configDoc(t, prod, 1, "", approverRoles("sara@example.test"))
	answer := r.send(t, prod, keyOwner, person)
	answer.is(t, http.StatusBadRequest, chain.CodeConfigInvalid)
	if answer.body["detail_code"] != settings.ProblemAddress {
		t.Fatalf("got %v, want detail_code %s", answer.body, settings.ProblemAddress)
	}
	channel := map[string]any{
		settingKey: settings.KeyApprovalChan, "target": stepRefund, settingType: "channel",
		settingValue: "ghp_" + strings.Repeat("a1", 12),
	}
	secret := r.send(t, prod, keyOwner, configDoc(t, prod, 1, "", channel))
	if secret.code != chain.CodeConfigInvalid || secret.body["detail_code"] != settings.ProblemSecret {
		t.Fatalf("got %v, want config-invalid settings-secret", secret.body)
	}
	if strings.Contains(secret.code+secret.body["sentence"].(string), "ghp_") || r.count.Load() != 0 {
		t.Fatal("the refusal echoed the secret or something applied")
	}
}

// @obligation AC-16
// A rollback is a new version with a higher sequence, classified and fit-checked like any other; the old version
// sent again is stale, never a step back.
func TestAC16ARollbackIsANewVersionClassifiedAndFitted(t *testing.T) {
	r := newConfigRoad(t, t.TempDir())
	v1 := configDoc(t, prod, 1, "", runBudget(500))
	r.send(t, prod, keyOwner, v1).appliedOK(t, "applied", 1, v1.digest())
	v2 := configDoc(t, prod, 2, v1.digest(), runBudget(300))
	r.send(t, prod, keyOther, v2).appliedOK(t, "applied", 2, v2.digest())
	r.send(t, prod, keyOwner, v1).is(t, http.StatusConflict, chain.CodeConfigSequenceStale)
	pounds := map[string]any{
		settingKey: settings.KeyBudgetRun, settingType: "money",
		settingValue: map[string]any{"amount_minor": 500, "currency": "GBP"},
	}
	unfit := r.send(t, prod, keyOwner, configDoc(t, prod, 3, v2.digest(), pounds))
	if unfit.code != chain.CodeConfigUnfit || unfit.body["detail_code"] != settings.CodeCurrencyDiffers {
		t.Fatalf("got %v, want config-unfit currency-differs", unfit.body)
	}
	rollback := configDoc(t, prod, 3, v2.digest(), runBudget(500))
	r.send(t, prod, keyOther, rollback).is(t, http.StatusForbidden, chain.CodeConfigNotOwner)
	r.send(t, prod, keyOwner, rollback).appliedOK(t, "applied", 3, rollback.digest())
	if head := r.head(t, prod); head.Sequence != 3 {
		t.Fatalf("got head %d, want the rollback at sequence 3", head.Sequence)
	}
}

// @obligation AC-19
// A version N+1 or a skipped N+2 naming another previous digest is config-chain-broken and nothing applies; N+2
// naming the applied digest applies.
func TestAC19ABrokenChainIsRefusedAndASkipNamingTheHeadApplies(t *testing.T) {
	r := newConfigRoad(t, t.TempDir())
	v1 := configDoc(t, prod, 1, "", runBudget(500))
	r.send(t, prod, keyOwner, v1).appliedOK(t, "applied", 1, v1.digest())
	other := "sha256:" + strings.Repeat("ab", 32)
	for _, sequence := range []int64{2, 3} {
		r.send(t, prod, keyOwner, configDoc(t, prod, sequence, other, runBudget(400))).
			is(t, http.StatusConflict, chain.CodeConfigChainBroken)
	}
	skipped := configDoc(t, prod, 3, v1.digest(), runBudget(400))
	r.send(t, prod, keyOther, skipped).appliedOK(t, "applied", 3, skipped.digest())
	if r.count.Load() != 2 {
		t.Fatalf("got %d applies, want 2", r.count.Load())
	}
}

// @obligation AC-19
// Each config road error path reaches the OnRefuse hook (observed state) with its code and environment: bad
// signature, wrong payload type, wrong media type, fit refusal, unknown and other environment, a checkConfigVersion
// refusal, the owner rule and a chain refusal.
func TestAC19EveryConfigRefusalReachesObservedState(t *testing.T) {
	r := newConfigRoad(t, t.TempDir())
	v1 := configDoc(t, prod, 1, "", runBudget(500))
	r.send(t, prod, keyOwner, v1).appliedOK(t, "applied", 1, v1.digest())
	steps := refusalPaths(t, r, v1.digest())
	var want []string
	for _, step := range steps {
		step.send().is(t, step.status, step.code)
		environment := prod
		if step.code == chain.CodeConfigUnknownEnvironment {
			environment = "qa"
		}
		want = append(want, step.code+"@"+environment)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if strings.Join(r.refused, " ") != strings.Join(want, " ") || r.count.Load() != 1 {
		t.Fatalf("got %v, want %v, each once", r.refused, want)
	}
}

// refusalPath is one config road error path: what it sends and the status and code it answers.
type refusalPath struct {
	status int
	code   string
	send   func() sent
}

// refusalPaths are the config road error paths after version 1, whose digest is head, applied in production.
func refusalPaths(t *testing.T, r *configRoad, head string) []refusalPath {
	t.Helper()
	release := map[string]any{settingKey: "schedule.when", settingType: "schedule", settingValue: "0 9 * * 1"}
	return []refusalPath{
		{http.StatusForbidden, chain.CodeSignerNotTrusted, func() sent {
			return r.send(t, prod, keyStranger, configDoc(t, prod, 2, head))
		}},
		{http.StatusForbidden, chain.CodeSignerNotTrusted, func() sent {
			return r.send(t, prod, keyOwnerTest, configDoc(t, prod, 2, head))
		}},
		{http.StatusBadRequest, chain.CodeBadBundle, func() sent {
			return r.put(t, prod, signedBundle(t, keyOwner, dsse.PayloadTypeRelease, configDoc(t, prod, 2, head)))
		}},
		{http.StatusBadRequest, chain.CodeWrongMediaType, func() sent {
			request := signedBundle(t, keyOwner, dsse.PayloadTypeConfigVersion, configDoc(t, prod, 2, head))
			return r.put(t, prod, request, "Content-Type", "application/json")
		}},
		{http.StatusConflict, chain.CodeConfigUnfit, func() sent {
			return r.send(t, prod, keyOwner, configDoc(t, prod, 2, head, release))
		}},
		{http.StatusConflict, chain.CodeConfigUnknownEnvironment, func() sent {
			return r.send(t, "qa", keyOwner, configDoc(t, "qa", 1, ""))
		}},
		{http.StatusConflict, chain.CodeConfigOtherEnvironment, func() sent {
			return r.send(t, prod, keyOwner, configDoc(t, staging, 1, ""))
		}},
		{http.StatusBadRequest, chain.CodeConfigInvalid, func() sent {
			return r.send(t, prod, keyOwner, configDoc(t, prod, 2, ""))
		}},
		{http.StatusForbidden, chain.CodeConfigNotOwner, func() sent {
			return r.send(t, prod, keyOther, configDoc(t, prod, 2, head, runBudget(900)))
		}},
		{http.StatusConflict, chain.CodeConfigChainBroken, func() sent {
			return r.send(t, prod, keyOwner, configDoc(t, prod, 2, "sha256:"+strings.Repeat("cd", 32)))
		}},
	}
}

// @obligation AC-19
// A store that cannot be written applies nothing and answers state-not-writable; an unset signer or code source
// refuses rather than applies.
func TestAC19AStoreThatCannotBeWrittenAppliesNothing(t *testing.T) {
	r := newConfigRoad(t, unwritable)
	r.send(t, prod, keyOwner, configDoc(t, prod, 1, "", runBudget(500))).
		is(t, http.StatusInternalServerError, chain.CodeStateNotWritable)
	bare := NewConfigHandler(ConfigOptions{Now: clockNow, Limiter: roomy()})
	plain := &configRoad{handler: bare}
	plain.send(t, prod, keyOwner, configDoc(t, prod, 1, "")).is(t, http.StatusForbidden, chain.CodeSignerNotTrusted)
	noCode := &configRoad{handler: NewConfigHandler(ConfigOptions{
		Signers: configSigners, Now: clockNow, Limiter: roomy(),
	})}
	unfit := noCode.send(t, prod, keyOwner, configDoc(t, prod, 1, ""))
	if unfit.code != chain.CodeConfigUnfit || unfit.body["detail_code"] != settings.CodeNotDeclaredByCode {
		t.Fatalf("got %v, want config-unfit without a code source", unfit.body)
	}
	broken := func(context.Context, string, string) (contract.CodeSettings, bool, error) {
		return contract.CodeSettings{}, false, errors.New("the release cannot be read")
	}
	failing := &configRoad{handler: NewConfigHandler(ConfigOptions{
		Signers: configSigners, Code: broken, Now: clockNow, Limiter: roomy(),
	})}
	failing.send(t, prod, keyOwner, configDoc(t, prod, 1, "")).
		is(t, http.StatusInternalServerError, chain.CodeStateNotWritable)
}
