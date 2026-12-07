package main

import (
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/serverid"
	"github.com/baori-ai/baori/runtime/internal/egret/settings"
)

// The facts of the unblock end-to-end tests: the release fixture whose refund agent declares its code settings, the
// path of the staging config route, the location the gate is asked for and an agent no release holds.
const (
	releaseFixture = "../../../packages/contract/conformance/release/pass/first-release.json"
	agentRefund    = "refund"
	agentMissing   = "billing"
	configPath     = "/_baori/v1/environments/" + stagingEnv + "/config"
	placeName      = "eu-main"
	locationPath   = "/_baori/v1/locations/" + placeName
	closedGuard    = "http://127.0.0.1:1"
	statementKid   = "egret-1"
	otherProjectID = "P-01M89HTRXP29V1Q0SWGP814FR9"
	guardSetting   = "BAORI_GUARD_URL"
	schemaOne      = "1.0.0"
	envelopeField  = "dsseEnvelope"
	mediaField     = "mediaType"
	docTypeField   = "doc_type"
	schemaField    = "schema_version"
)

// unblockRig is a connector wired for real through wire and serving its public address, with a statement key the
// test holds pinned as Egret's document key and a state that trusts Egret, so a reply's statement is applied.
type unblockRig struct {
	*roadRig
	document *ecdsa.PrivateKey
	project  string
}

// newUnblockRig wires the connector over a first policy that change may edit, and installs that policy.
func newUnblockRig(t *testing.T, change func(*contract.TrustPolicy, signingKey)) *unblockRig {
	t.Helper()
	r := newUnblockRigWithNoPolicy(t, change)
	if err := r.parts.FirstPolicy(t.Context()); err != nil {
		t.Fatalf("the first policy was not installed: %v", err)
	}
	return r
}

// newUnblockRigWithNoPolicy wires the connector over a first policy that change may edit, and does not install it yet.
func newUnblockRigWithNoPolicy(t *testing.T, change func(*contract.TrustPolicy, signingKey)) *unblockRig {
	t.Helper()
	return newUnblockRigOver(t, change, nil)
}

// newUnblockRigOver is newUnblockRigWithNoPolicy with settings that replace the rig's own, such as no origin.
func newUnblockRigOver(t *testing.T, change func(*contract.TrustPolicy, signingKey), over map[string]string,
) *unblockRig {
	t.Helper()
	one, two, ci := newSigningKey(t), newSigningKey(t), newSigningKey(t)
	trust := policyWith(1, "", one, two)
	if change != nil {
		change(&trust, ci)
	}
	first := signed(t, trust, one)
	document := newComposeKey(t)
	der, err := x509.MarshalPKIXPublicKey(document.Public())
	if err != nil {
		t.Fatal(err)
	}
	store := &egret.MemoryStore{}
	key, err := egret.MarshalKey(newSigningKey(t).private)
	if err != nil || store.Save(egret.State{ServerKey: key, Trust: egret.Confirmed}) != nil {
		t.Fatalf("the server key was not kept: %v", err)
	}
	feed := filepath.Join(t.TempDir(), "policy-feed.json")
	values := map[string]string{
		originSetting: serverOrigin, egretOriginSetting: egretOrigin, feedSetting: feed,
		countsSetting: filepath.Join(t.TempDir(), "counts.json"), docSetting: base64.StdEncoding.EncodeToString(der),
		guardSetting: closedGuard,
	}
	maps.Copy(values, over)
	c := wireChainWith(t, first, values, store)
	road := &roadRig{
		wiredChain: c, first: first, one: one, two: two, feed: feed, store: store,
		server: egret.ServerID(egret.State{ServerKey: key}),
	}
	return &unblockRig{roadRig: road, document: document, project: string(trust.Project)}
}

// observed is the next observed state the wired observer gives.
func (r *unblockRig) observed(t *testing.T) egret.ObservedState {
	t.Helper()
	return r.parts.Observe(t.Context(), egret.ObservedState{Environment: stagingEnv, Release: "r1"}, time.Time{})
}

// lastRefusal is the code of the last refusal the next observed state carries.
func (r *unblockRig) lastRefusal(t *testing.T) string {
	t.Helper()
	if last := r.observed(t).LastRefusal; last != nil {
		return last.Code
	}
	return ""
}

// keepServing writes the release fixture as the release the road kept for staging, the way the apply pipeline keeps
// a release that ran: the signed desired state and the release bundle whose digests it names.
func keepServing(t *testing.T, dir string) {
	t.Helper()
	payload, err := os.ReadFile(releaseFixture)
	if err != nil {
		t.Fatal(err)
	}
	envelope, _ := json.Marshal(dsse.Envelope{
		PayloadType: string(dsse.PayloadTypeRelease), Payload: base64.StdEncoding.EncodeToString(payload),
		Signatures: []dsse.Signature{{KeyID: "k", Sig: base64.StdEncoding.EncodeToString([]byte("sig"))}},
	})
	bundle, _ := json.Marshal(map[string]any{mediaField: dsse.BundleMediaType, envelopeField: json.RawMessage(envelope)})
	desired := egret.DesiredState{
		Environment: stagingEnv, ReleaseDigest: chain.DigestOf(payload),
		SigstoreBundleRef: egret.BundleRef{Digest: chain.DigestOf(bundle)},
	}
	desired.Sequence = 1
	raw, _ := json.Marshal(desired)
	held, _ := json.Marshal(dsse.Envelope{PayloadType: "x", Payload: base64.StdEncoding.EncodeToString(raw)})
	file, _ := json.Marshal(map[string][]byte{"envelope": held, "release_bundle": bundle})
	folder := filepath.Join(dir, "road-releases")
	name := strings.TrimPrefix(desired.ReleaseDigest, "sha256:") + ".json"
	if os.MkdirAll(folder, 0o700) != nil || os.WriteFile(filepath.Join(folder, name), file, 0o600) != nil {
		t.Fatal("keeping the serving release")
	}
}

// configVersion is a config version of an agent for staging at a sequence that changes no setting.
func configVersion(t *testing.T, agent string, sequence int64) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		schemaField: schemaOne, docTypeField: "baori.config-version", "config_id": "01M8XC0000000000000000000A",
		"agent": agent, docEnvironment: stagingEnv, "sequence": sequence, "created_at": "2026-12-03T09:00:00Z",
		"made_for": "sha256:" + strings.Repeat("5e", 32), "values": []any{},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// stateOf is the state field of a config answer.
func stateOf(answer reply) string {
	var body struct {
		State string `json:"state"`
	}
	_ = json.Unmarshal([]byte(answer.body), &body)
	return body.State
}

// @obligation AC-90
// TestAC90ASignedConfigVersionIsAppliedThroughTheServedRoadAndAResendIsAlreadyApplied proves the config route the
// real wiring mounts: a version a policy key signed is fitted to the code settings of the release serving staging,
// applied and kept beside the road's sequences, and sent again it answers already-applied.
func TestAC90ASignedConfigVersionIsAppliedThroughTheServedRoadAndAResendIsAlreadyApplied(t *testing.T) {
	r := newUnblockRig(t, nil)
	keepServing(t, r.dir)
	body := bundleOf(dsse.PayloadTypeConfigVersion, configVersion(t, agentRefund, 1), r.one)
	first := r.call(t, http.MethodPut, configPath, dsse.BundleMediaType, body)
	if first.status != http.StatusOK || stateOf(first) != "applied" || first.header.Get(digestHeader) != r.first.Digest {
		t.Fatalf("the config version answered %d %s", first.status, first.body)
	}
	again := r.call(t, http.MethodPut, configPath, dsse.BundleMediaType, body)
	if again.status != http.StatusOK || stateOf(again) != "already-applied" {
		t.Fatalf("the resend answered %d %s", again.status, again.body)
	}
	applied, found, err := (&settings.Store{Dir: r.dir}).Get(agentRefund, stagingEnv)
	if err != nil || !found || applied.Sequence != 1 {
		t.Fatalf("the applied version is %+v %v %v", applied, found, err)
	}
}

// @obligation AC-90
// TestAC90ARefusedConfigVersionReachesTheNextObservedStateWithItsCode proves the refusal hook every road route is
// mounted behind: a version for an agent the serving release does not hold, and one sent with the wrong media type,
// each reach the next observed state with their own code, before any runner ran.
func TestAC90ARefusedConfigVersionReachesTheNextObservedStateWithItsCode(t *testing.T) {
	r := newUnblockRig(t, nil)
	keepServing(t, r.dir)
	unfit := r.call(t, http.MethodPut, configPath, dsse.BundleMediaType,
		bundleOf(dsse.PayloadTypeConfigVersion, configVersion(t, agentMissing, 1), r.one))
	if unfit.code != chain.CodeConfigUnfit {
		t.Fatalf("a version for no agent of the release answered %d %s", unfit.status, unfit.body)
	}
	if got := r.lastRefusal(t); got != chain.CodeConfigUnfit {
		t.Fatalf("the next observed state carries %q, want %q", got, chain.CodeConfigUnfit)
	}
	wrong := r.call(t, http.MethodPut, configPath, "application/json", []byte(`{}`))
	if wrong.code != chain.CodeWrongMediaType || r.lastRefusal(t) != chain.CodeWrongMediaType {
		t.Fatalf("a wrong media type answered %s and observed %q", wrong.body, r.lastRefusal(t))
	}
}

// statementFor is an Egret statement signed by the pinned document key for an audience, at a checkpoint.
func (r *unblockRig) statementFor(t *testing.T, audience egret.StatementAudience, checkpoint int64) string {
	t.Helper()
	signer, err := dsse.NewSigner(statementKid, dsse.SchemeECDSAP256SHA256, r.document)
	if err != nil {
		t.Fatal(err)
	}
	fresh := egret.NewFreshness(testNow().Add(-time.Minute), 10*time.Minute, checkpoint)
	envelope, err := egret.SignDocument(signer, dsse.PayloadTypeC9EgretStatement, egret.EgretStatement{
		Audience: audience, CompanyState: "active",
		AuditCheckpoint: egret.AuditCheckpoint{
			Sequence: checkpoint, Digest: "sha256:" + strings.Repeat("ab", 32), IssuedAt: fresh.IssuedAt,
		},
		Freshness: fresh, ContractVersion: egret.ContractVersion,
	})
	if err != nil {
		t.Fatalf("signing the statement: %v", err)
	}
	return string(envelope)
}

// @obligation AC-90
// TestAC90AStatementForAnotherServerIsRefusedAndOneForThisServerApplies proves the wired pipeline's audience: the
// server is the serverid name the enrol request and observed state carry and is always compared, the project is the
// policy's and is compared once that policy is in force (the rig installs one), a statement for another server is
// refused statement-audience-mismatch into observed state, one for this server applies, and one for this server but
// another project is refused while the policy is in force.
func TestAC90AStatementForAnotherServerIsRefusedAndOneForThisServerApplies(t *testing.T) {
	r := newUnblockRig(t, nil)
	here := serverid.Name(envFrom(r.env))
	if here == "" || here != serverid.Of(envFrom(r.env)).Name {
		t.Fatalf("the server name is %q", here)
	}
	other := r.statementFor(t, egret.StatementAudience{Project: r.project, Server: "another.example.test"}, 1)
	r.parts.Apply(t.Context(), egret.Reply{Statement: other})
	if state, _ := r.store.Load(); state.Statement != nil {
		t.Fatal("a statement for another server was kept")
	}
	if got := r.lastRefusal(t); got != chain.CodeStatementAudienceMismatch {
		t.Fatalf("the next observed state carries %q", got)
	}
	r.parts.Apply(t.Context(), egret.Reply{
		Statement: r.statementFor(t, egret.StatementAudience{Project: r.project, Server: here}, 2),
	})
	if state, _ := r.store.Load(); state.Statement == nil || state.Statement.Sequence != 2 {
		t.Fatalf("the statement for this server was not kept: %+v", state.Statement)
	}
	r.parts.Apply(t.Context(), egret.Reply{
		Statement: r.statementFor(t, egret.StatementAudience{Project: otherProjectID, Server: here}, 3),
	})
	if state, _ := r.store.Load(); state.Statement == nil || state.Statement.Sequence != 2 {
		t.Fatalf("a statement for another project was kept: %+v", state.Statement)
	}
}
