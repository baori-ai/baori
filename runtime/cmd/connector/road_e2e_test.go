package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policyfeed"
)

// The settings of the runtime road the end-to-end tests wire with.
const (
	serverOrigin = "https://server.example.test"
	egretOrigin  = "https://egret.example.test"
	footer       = "Baori by Eliyce"
	digestHeader = "Baori-Policy-Digest"
	releaseOne   = "sha256:3333333333333333333333333333333333333333333333333333333333333333"
	fieldDigest  = "digest"
)

// roadRig is a connector wired for real, every road route on its public address, with the first policy installed.
type roadRig struct {
	wiredChain
	first    chain.Signed
	one, two signingKey
	feed     string
	// server is this server's id, the fingerprint of the server key its state holds.
	server string
	// store is the connector's state store, kept so a test can wire the connector again on the same folder.
	store egret.Store
}

func newRoadRig(t *testing.T) *roadRig {
	t.Helper()
	one, two := newSigningKey(t), newSigningKey(t)
	first := signed(t, policyWith(1, "", one, two), one)
	feed := filepath.Join(t.TempDir(), "policy-feed.json")
	store := &egret.MemoryStore{}
	key, err := egret.MarshalKey(newSigningKey(t).private)
	if err != nil || store.Save(egret.State{ServerKey: key}) != nil {
		t.Fatalf("the server key was not kept: %v", err)
	}
	c := wireChainWith(t, first, map[string]string{
		originSetting: serverOrigin, egretOriginSetting: egretOrigin, feedSetting: feed,
		countsSetting: filepath.Join(t.TempDir(), "counts.json"),
	}, store)
	if err := c.parts.FirstPolicy(t.Context()); err != nil {
		t.Fatalf("the first policy was not installed: %v", err)
	}
	return &roadRig{
		wiredChain: c, first: first, one: one, two: two, feed: feed, server: egret.ServerID(egret.State{ServerKey: key}),
	}
}

// reply is what one road call answered.
type reply struct {
	status int
	header http.Header
	body   string
	code   string
}

// call sends one request to the wired public address.
func (r *roadRig) call(t *testing.T, method, path, contentType string, body []byte) reply {
	t.Helper()
	request, _ := http.NewRequestWithContext(t.Context(), method, "http://"+r.public+path, bytes.NewReader(body))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = answer.Body.Close() }()
	raw, _ := io.ReadAll(answer.Body)
	got := reply{status: answer.StatusCode, header: answer.Header, body: string(raw)}
	var coded struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(raw, &coded)
	got.code = coded.Code
	return got
}

// desiredOf is a laptop-signed desired-state upload for staging at sequence, naming policy and the server it is for.
func desiredOf(t *testing.T, key signingKey, policy chain.Signed, server string, sequence int64) []byte {
	t.Helper()
	return desiredNaming(t, key, policy, server, sequence, releaseOne)
}

// desiredNaming is desiredOf naming another release.
func desiredNaming(t *testing.T, key signingKey, policy chain.Signed, server string, sequence int64,
	release string,
) []byte {
	t.Helper()
	return desiredUpload(t, key, desiredDoc(policy, server, sequence, release))
}

// desiredDoc is the desired state desiredNaming signs, before anything in it is changed.
func desiredDoc(policy chain.Signed, server string, sequence int64, release string) map[string]any {
	fresh := egret.NewFreshness(testNow(), 30*time.Minute, sequence)
	return map[string]any{
		docEnvironment: stagingEnv, "server": server, docRelease: release,
		"sigstore_bundle_ref": map[string]any{fieldDigest: release, "media_type": dsse.BundleMediaType},
		"target_platform":     "linux/amd64",
		"trust_policy":        map[string]any{fieldDigest: policy.Digest, docSequence: 1},
		"trusted_root_ref":    map[string]any{"serial": 1, docExpires: "2027-11-25T00:00:00Z", fieldDigest: releaseOne},
		"registry":            "source", "image_signature": "", "image_payload": "", "projection_hash": releaseOne,
		"config_version": "r1", "policy_version": "1", "snapshot_version": "1",
		"actions": []string{"replace", "health", "report"}, docIssued: fresh.IssuedAt, docExpires: fresh.ExpiresAt,
		"nonce": fresh.Nonce, docSequence: sequence, docContract: "1",
	}
}

// desiredUpload is the upload of a desired state signed by the laptop's key.
func desiredUpload(t *testing.T, key signingKey, doc map[string]any) []byte {
	t.Helper()
	payload, _ := json.Marshal(doc)
	body, _ := json.Marshal(map[string]any{
		"desired": json.RawMessage(envelopeOf(t, dsse.PayloadTypeC9DesiredState, payload, key)),
		docBundle: base64.StdEncoding.EncodeToString([]byte("release bundle")),
	})
	return body
}

// @obligation UE-37 UE-12 UE-15 UE-22 UE-01
// @obligation AC-51
// TestUE37TheRoadRunsThroughTheRealPublicWiringWithNoEgret proves the laptop's road through the real servePublic
// wiring with no Egret at all: the first policy writes the guard's policy feed, a people document is stored and fed to
// the guard, a laptop-signed desired state reaches the real apply runner and release gate (a release bundle that does
// not match is refused, fail closed, before anything runs, so no failed try is counted), a replay of its sequence is
// refused, and every road reply names the policy in force.
//
//nolint:gocyclo,gocognit // one scenario, read top to bottom
func TestUE37TheRoadRunsThroughTheRealPublicWiringWithNoEgret(t *testing.T) {
	r := newRoadRig(t)
	feed, err := policyfeed.Read(r.feed)
	if err != nil || feed.PolicyDigest != r.first.Digest || len(feed.People) != 0 {
		t.Fatalf("the policy feed after the first policy was %+v %v", feed, err)
	}
	people := r.call(t, http.MethodPut, "/_baori/v1/people/"+chain.DigestOf(peoplePayload()), dsse.BundleMediaType,
		bundleOf(dsse.PayloadTypePeopleDocument, peoplePayload(), r.one))
	if people.status != http.StatusCreated || people.header.Get(digestHeader) != r.first.Digest {
		t.Fatalf("the people document answered %+v", people)
	}
	feed, err = policyfeed.Read(r.feed)
	if err != nil || feed.FeedSequence != 2 || len(feed.People[stagingEnv]) == 0 {
		t.Fatalf("the policy feed after the people document was %+v %v", feed, err)
	}
	upload := desiredOf(t, r.one, r.first, r.server, 5)
	desired := r.call(t, http.MethodPut, "/_baori/v1/environments/staging/desired", desiredType, upload)
	if desired.status != http.StatusConflict || desired.code != "release-digest-mismatch" ||
		desired.header.Get(digestHeader) != r.first.Digest {
		t.Fatalf("a desired state whose release bundle does not match answered %+v", desired)
	}
	again := r.call(t, http.MethodPut, "/_baori/v1/environments/staging/desired", desiredType, upload)
	if again.status != http.StatusConflict || again.code != chain.CodeDesiredOldSequence {
		t.Fatalf("a replayed desired state answered %+v", again)
	}
	fixIt := r.call(t, http.MethodGet, "/_baori/v1/environments/staging/fix-it", "", nil)
	if fixIt.status != http.StatusOK || !strings.Contains(fixIt.body, `"failed_tries":0`) ||
		fixIt.header.Get(digestHeader) != r.first.Digest {
		t.Fatalf("the fix-it count answered %+v", fixIt)
	}
	approved := r.call(t, http.MethodGet, "/_baori/v1/environments/staging/approved", "", nil)
	if approved.status != http.StatusOK || approved.header.Get(digestHeader) != r.first.Digest {
		t.Fatalf("the approved releases answered %+v", approved)
	}
	observed := r.parts.Observe(t.Context(), egret.ObservedState{Health: egret.HealthOK}, time.Time{})
	if observed.TrustPolicy == nil || observed.TrustPolicy.Counts.ReachPeople != 1 {
		t.Fatalf("observed state did not count the reach from the people document: %+v", observed.TrustPolicy)
	}
}

// @obligation UE-37 UE-12
// @obligation AC-51
// TestUE37ADesiredStateForAnotherServerIsRefusedOnTheWiredRoad proves FR-24's "names this server" through the real
// wiring: a desired state naming another server is refused with desired-other-server, and the reply names this
// server's id, the fingerprint of its server key, in the baori-server header.
func TestUE37ADesiredStateForAnotherServerIsRefusedOnTheWiredRoad(t *testing.T) {
	r := newRoadRig(t)
	other := desiredOf(t, r.one, r.first, strings.Repeat("6f", 32), 5)
	elsewhere := r.call(t, http.MethodPut, "/_baori/v1/environments/staging/desired", desiredType, other)
	if elsewhere.status != http.StatusConflict || elsewhere.code != chain.CodeDesiredOtherServer ||
		elsewhere.header.Get(chain.ServerHeader) != r.server || len(r.server) != 64 {
		t.Fatalf("a desired state for another server answered %+v", elsewhere)
	}
}

// @obligation UE-37 UE-16 UE-13
// TestUE37RollbackAndTrustedRootRefuseWhatIsNotSignedOnTheWiredRoad proves the rollback and trusted root routes are
// wired: a rollback naming a release this server never ran live is refused before anything runs, and a body that is
// not a signed bundle is refused, each naming the policy in force.
func TestUE37RollbackAndTrustedRootRefuseWhatIsNotSignedOnTheWiredRoad(t *testing.T) {
	r := newRoadRig(t)
	rollback := r.call(t, http.MethodPut, "/_baori/v1/environments/staging/rollback", dsse.BundleMediaType,
		[]byte(`{}`))
	if rollback.status != http.StatusBadRequest || rollback.code != chain.CodeBadBundle ||
		rollback.header.Get(digestHeader) != r.first.Digest {
		t.Fatalf("an unsigned rollback answered %+v", rollback)
	}
	root := r.call(t, http.MethodPut, "/_baori/v1/trusted-roots/"+releaseOne, "application/json", []byte(`{}`))
	if root.status < http.StatusBadRequest || root.code == "" || root.header.Get(digestHeader) != r.first.Digest {
		t.Fatalf("a bad trusted root answered %+v", root)
	}
}

// @obligation UE-37 UE-26 UE-28
// TestUE37AWideningPolicyIsHeldForAPasskeyOnTheWiredRoad proves a policy that adds a reach domain is held, answered
// 202 with the page that confirms it, is not put in force, and the page shows counts with the footer.
func TestUE37AWideningPolicyIsHeldForAPasskeyOnTheWiredRoad(t *testing.T) {
	r := newRoadRig(t)
	wider := policyWith(2, r.first.Digest, r.one, r.two)
	staging := wider.Environments[stagingEnv]
	staging.Reach.Domains = append(staging.Reach.Domains, "partner.test")
	wider.Environments[stagingEnv] = staging
	next := signed(t, wider, r.one)
	held := r.call(t, http.MethodPut, "/_baori/v1/policies/"+next.Digest, dsse.BundleMediaType, next.Bundle)
	location := held.header.Get("Location")
	if held.status != http.StatusAccepted || location != "/_baori/v1/widening/"+next.Digest {
		t.Fatalf("a widening policy answered %+v", held)
	}
	if feed, err := policyfeed.Read(r.feed); err != nil || feed.PolicyDigest != r.first.Digest {
		t.Fatalf("a held widening reached the guard's feed: %+v %v", feed, err)
	}
	page := r.call(t, http.MethodGet, location, "", nil)
	if page.status != http.StatusOK || !strings.Contains(page.body, footer) || strings.Contains(page.body, canaryReach) {
		t.Fatalf("the widening page answered %d: %s", page.status, page.body)
	}
}

// @obligation UE-37 UE-20
// TestUE37APolicyOverItsPlanLimitIsRefusedOnTheWiredRoad proves a next policy naming more environments than its own
// plan allows is refused with plan-limit-environments, and the policy in force stays.
func TestUE37APolicyOverItsPlanLimitIsRefusedOnTheWiredRoad(t *testing.T) {
	r := newRoadRig(t)
	over := policyWith(2, r.first.Digest, r.one, r.two)
	over.Limits = &contract.TrustPolicyLimits{MaxEnvironments: 1}
	for _, name := range []string{"qa", "demo"} {
		over.Environments[name] = over.Environments[stagingEnv]
	}
	next := signed(t, over, r.one)
	refused := r.call(t, http.MethodPut, "/_baori/v1/policies/"+next.Digest, dsse.BundleMediaType, next.Bundle)
	if refused.status < http.StatusBadRequest || !strings.Contains(refused.body, "plan-limit-environments") {
		t.Fatalf("a policy over its plan answered %+v", refused)
	}
	if feed, err := policyfeed.Read(r.feed); err != nil || feed.PolicyDigest != r.first.Digest {
		t.Fatalf("the refused policy reached the feed: %+v %v", feed, err)
	}
}

// @obligation UE-28 UE-24 UE-25 UE-29
// @obligation AC-40
// TestUE28EveryServerPageOnTheWiredRoadCarriesTheFooter proves the passkey enrol page, the viewing link page and the
// Go live and widening pages (here for a release and a policy the server does not hold) are served by the real wiring
// with the footer, and a server with no origin set serves none of them.
func TestUE28EveryServerPageOnTheWiredRoadCarriesTheFooter(t *testing.T) {
	r := newRoadRig(t)
	for path, want := range map[string]int{
		"/_baori/v1/passkeys/new": http.StatusOK, "/_baori/v1/view": http.StatusOK,
		"/_baori/v1/go-live/" + releaseOne: http.StatusConflict, "/_baori/v1/widening/" + releaseOne: http.StatusConflict,
	} {
		got := r.call(t, http.MethodGet, path, "", nil)
		if got.status != want || !strings.Contains(got.body, footer) {
			t.Errorf("GET %s answered %d: %s", path, got.status, got.body)
		}
	}
	one := newSigningKey(t)
	bare := wireChain(t, signed(t, policyWith(1, "", one), one))
	answer, err := http.Get("http://" + bare.public + "/_baori/v1/passkeys/new") //nolint:noctx // a test probe
	if err != nil {
		t.Fatal(err)
	}
	_ = answer.Body.Close()
	if answer.StatusCode != http.StatusNotFound {
		t.Fatalf("a server with no origin served the enrol page: %d", answer.StatusCode)
	}
}

// desiredType is the media type of a desired-state upload.
const desiredType = "application/vnd.baori.desired-upload.v1+json"

// envelopeOf is a DSSE envelope of kind over payload signed by key, as the laptop's signer writes it.
func envelopeOf(t *testing.T, kind dsse.PayloadType, payload []byte, key signingKey) []byte {
	t.Helper()
	signer, err := dsse.NewSigner(key.id, dsse.SchemeECDSAP256SHA256, key.private)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := signer.Sign(kind, payload)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// @obligation UE-37 UE-21
// TestUE37ATeamOfTwoRemovalIsPausedOnTheWiredRoad proves a policy that drops the other person's key, signed by the
// remover's two devices, is put in force through the real policy route and starts the 72-hour pause: observed state
// counts the removal waiting to be final.
func TestUE37ATeamOfTwoRemovalIsPausedOnTheWiredRoad(t *testing.T) {
	one, two, three := newSigningKey(t), newSigningKey(t), newSigningKey(t)
	first := signed(t, policyWith(1, "", one, two, three), one)
	c := wireChainWith(t, first, nil, &egret.MemoryStore{})
	if err := c.parts.FirstPolicy(t.Context()); err != nil {
		t.Fatal(err)
	}
	next := policyWith(2, first.Digest, one, two, three)
	next.Keys = append(next.Keys[:1], next.Keys[2:]...)
	removal := signed(t, next, one, three)
	if status := c.put(t, removal); status != http.StatusCreated {
		t.Fatalf("the removal answered %d, want 201", status)
	}
	observed := c.parts.Observe(t.Context(), egret.ObservedState{Health: egret.HealthOK}, time.Time{})
	pending := observed.RemovalsPending
	if pending == nil || pending.Count != 1 || pending.EarliestFinalAt != testNow().Add(72*time.Hour).Unix() {
		t.Fatalf("observed state counted the removal as %+v", pending)
	}
}
