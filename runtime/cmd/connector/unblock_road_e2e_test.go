package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/erase"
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
	c := wireChainWith(t, first, map[string]string{
		originSetting: serverOrigin, egretOriginSetting: egretOrigin, feedSetting: feed,
		countsSetting: filepath.Join(t.TempDir(), "counts.json"), docSetting: base64.StdEncoding.EncodeToString(der),
		guardSetting: closedGuard,
	}, store)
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
		Statement: r.statementFor(t, egret.StatementAudience{Project: "P-01M89HTRXP29V1Q0SWGP814FR9", Server: here}, 3),
	})
	if state, _ := r.store.Load(); state.Statement == nil || state.Statement.Sequence != 2 {
		t.Fatalf("a statement for another project was kept: %+v", state.Statement)
	}
}

// @obligation AC-70
// TestAC70WithNoTrustPolicyAStatementForThisServerAppliesAndAPolicyArrivingLaterAddsTheProject proves the wired
// audience is read per statement: before any trust policy the server alone is compared, so a statement for this server
// applies whatever project it names and one for another server is refused; once the first policy is installed its
// project is compared too, so a statement for another project is refused and one for the policy's project applies.
func TestAC70WithNoTrustPolicyAStatementForThisServerAppliesAndAPolicyArrivingLaterAddsTheProject(t *testing.T) {
	r := newUnblockRigWithNoPolicy(t, nil)
	here := serverid.Name(envFrom(r.env))
	otherProject := "P-01M89HTRXP29V1Q0SWGP814FR9"
	kept := func(want int64) {
		t.Helper()
		if state, _ := r.store.Load(); state.Statement == nil || state.Statement.Sequence != want {
			t.Fatalf("got statement %+v, want sequence %d kept", state.Statement, want)
		}
	}
	r.parts.Apply(t.Context(), egret.Reply{
		Statement: r.statementFor(t, egret.StatementAudience{Project: otherProject, Server: "another.example.test"}, 1),
	})
	if state, _ := r.store.Load(); state.Statement != nil {
		t.Fatal("a statement for another server was kept with no policy")
	}
	r.parts.Apply(t.Context(), egret.Reply{
		Statement: r.statementFor(t, egret.StatementAudience{Project: otherProject, Server: here}, 2),
	})
	kept(2)
	if err := r.parts.FirstPolicy(t.Context()); err != nil {
		t.Fatalf("the first policy was not installed: %v", err)
	}
	r.parts.Apply(t.Context(), egret.Reply{
		Statement: r.statementFor(t, egret.StatementAudience{Project: otherProject, Server: here}, 3),
	})
	kept(2)
	if got := r.lastRefusal(t); got != chain.CodeStatementAudienceMismatch {
		t.Fatalf("the next observed state carries %q", got)
	}
	r.parts.Apply(t.Context(), egret.Reply{
		Statement: r.statementFor(t, egret.StatementAudience{Project: r.project, Server: here}, 4),
	})
	kept(4)
}

// locationRequest is a location request for staging in eu-main, living from now for 200 seconds.
func locationRequest() []byte {
	now := testNow()
	raw, _ := json.Marshal(map[string]any{
		"location": placeName, "account": "123456789012", "region": "eu-west-1",
		"environments": []any{map[string]any{"name": stagingEnv, envProduction: false}},
		docNonce:       "Zx8q2v7mF0xYp3LkT9wZbaaa", docIssued: now.Add(-10 * time.Second).Format(time.RFC3339),
		"expires_at": now.Add(200 * time.Second).Format(time.RFC3339), "contract_version": "1",
	})
	return raw
}

// @obligation AC-90
// TestAC90TheLocationComparisonAndSamplesRoutesAnswerThroughTheMountedMux proves the location gate, the comparison
// page and the samples page each answer on the served public address: a location call is checked against the policy
// in force, and with no location driver set a well-signed call is refused location-driver-failed into observed state.
//
//nolint:funlen // one table of location calls, then the two pages
func TestAC90TheLocationComparisonAndSamplesRoutesAnswerThroughTheMountedMux(t *testing.T) {
	r := newUnblockRig(t, nil)
	request := locationRequest()
	cases := []struct {
		path, contentType string
		body              []byte
		status            int
		code              string
	}{
		{locationPath, "application/json", request, http.StatusBadRequest, chain.CodeWrongMediaType},
		{
			locationPath, dsse.BundleMediaType, bundleOf(dsse.PayloadTypeLocationRequest, request, newSigningKey(t)),
			http.StatusForbidden, chain.CodeSignerNotTrusted,
		},
		{
			locationPath, dsse.BundleMediaType, bundleOf(dsse.PayloadTypeLocationRequest, request, r.one),
			http.StatusBadGateway, chain.CodeLocationDriverFailed,
		},
		{
			locationPath + "/environments/" + stagingEnv, dsse.BundleMediaType,
			bundleOf(dsse.PayloadTypeLocationRequest, request, r.one), http.StatusBadGateway,
			chain.CodeLocationDriverFailed,
		},
	}
	for i, c := range cases {
		got := r.call(t, http.MethodPut, c.path, c.contentType, c.body)
		if got.status != c.status || got.code != c.code {
			t.Errorf("location case %d answered %d %s, want %d %s", i, got.status, got.body, c.status, c.code)
		}
	}
	if got := r.lastRefusal(t); got != chain.CodeLocationDriverFailed {
		t.Fatalf("the next observed state carries %q", got)
	}
	for _, path := range []string{"/_baori/v1/compare", "/_baori/v1/samples"} {
		page := r.call(t, http.MethodGet, path, "", nil)
		if page.status != http.StatusOK || !strings.Contains(page.header.Get("Content-Type"), "text/html") {
			t.Errorf("GET %s answered %d %s", path, page.status, page.header.Get("Content-Type"))
		}
		post := r.call(t, http.MethodPost, path, "application/json", []byte(`{"link":"not a link"}`))
		if post.status < http.StatusBadRequest || post.code == "" {
			t.Errorf("POST %s answered %d %s", path, post.status, post.body)
		}
	}
}

// @obligation AC-90
// TestAC90ADesiredStateAStoredCIKeySignedPassesTheSignersOnTheServedRoute proves the desired route's signers take a
// stored CI key the policy lists for staging: its desired state goes past the signer check to the release gate, as a
// person's does, while a key no policy holds is still desired-outside-policy.
func TestAC90ADesiredStateAStoredCIKeySignedPassesTheSignersOnTheServedRoute(t *testing.T) {
	var ci signingKey
	r := newUnblockRig(t, func(trust *contract.TrustPolicy, key signingKey) {
		ci = key
		id, public := contract.Digest(key.id), key.spki
		trust.CIIdentities = []contract.TrustPolicyCIIdentitiesItem{{
			Provider: "circleci", Issuer: "https://oidc.circleci.com/org/0b8f2d6a-1c3e-4f5a-9b7c-2d4e6f8a0b1c",
			Signing: "key", KeyID: &id, PublicKey: &public, Scope: []string{chain.ScopeTest}, Label: "CircleCI, main",
			AddedAt: "2026-11-27T08:00:00Z", Claims: map[string]json.RawMessage{
				"oidc.circleci.com/project-id":             json.RawMessage(`"6c1a2b3d-4e5f-4a7b-8c9d-0e1f2a3b4c5d"`),
				"oidc.circleci.com/pipeline-definition-id": json.RawMessage(`"9d8c7b6a-5f4e-4d3c-8b2a-1f0e9d8c7b6a"`),
				"oidc.circleci.com/checkout-source":        json.RawMessage(`"github.com/acme/shop"`),
				"oidc.circleci.com/checkout-ref":           json.RawMessage(`"refs/heads/main"`),
			},
		}}
	})
	path := "/_baori/v1/environments/" + stagingEnv + "/desired"
	stranger := r.call(t, http.MethodPut, path, desiredType, desiredOf(t, newSigningKey(t), r.first, r.server, 1))
	if stranger.code != chain.CodeDesiredOutsidePolicy {
		t.Fatalf("a key no policy holds answered %d %s", stranger.status, stranger.body)
	}
	byCI := r.call(t, http.MethodPut, path, desiredType, desiredOf(t, ci, r.first, r.server, 2))
	if byCI.code != "release-digest-mismatch" {
		t.Fatalf("the stored CI key's desired state answered %d %s", byCI.status, byCI.body)
	}
}

// chainPatterns reads every route pattern the chain package declares: each string constant that is a method and a
// path under /_baori/.
func chainPatterns(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "..", "internal", "egret", "chain", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	route := regexp.MustCompile(`^(GET|PUT|POST|DELETE|PATCH) /_baori/`)
	var patterns []string
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			if literal, ok := node.(*ast.BasicLit); ok && literal.Kind == token.STRING {
				if value, err := strconv.Unquote(literal.Value); err == nil && route.MatchString(value) {
					patterns = append(patterns, value)
				}
			}
			return true
		})
	}
	return patterns
}

// @obligation AC-90
// TestAC90EveryChainRouteIsMountedFromTheOneRouteList proves no route can be missed: every route pattern the chain
// package declares, and the erase routes, is in roadPatterns (or is the policy or source upload) and is served on the
// public mux the real wiring builds, with an origin and a run log folder set.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC90EveryChainRouteIsMountedFromTheOneRouteList(t *testing.T) {
	patterns := slices.Concat(chainPatterns(t), erase.Patterns())
	if len(patterns) < 25 || !slices.Contains(patterns, chain.ConfigPattern) {
		t.Fatalf("the chain patterns read are %v", patterns)
	}
	r := newUnblockRig(t, nil)
	values := map[string]string{runLogSetting: t.TempDir()}
	for key, value := range r.env {
		values[key] = value
	}
	on := servedParts(t)
	on.settings.Env = envFrom(values)
	w := wiring{clock: chainClock{}, log: &bytes.Buffer{}, ctx: t.Context()}
	roads, err := w.roadOf(envFrom(values), t.TempDir(), on.chain)
	if err != nil {
		t.Fatal(err)
	}
	on.road = roads
	mux := w.publicMux(on)
	listed := roadPatterns()
	for _, pattern := range patterns {
		if !served(mux, pattern) {
			t.Errorf("%s is not mounted", pattern)
		}
		if pattern != chain.PolicyPattern && pattern != chain.SourcePattern && !slices.Contains(listed, pattern) {
			t.Errorf("%s is not in roadPatterns", pattern)
		}
	}
	if served(http.NewServeMux(), chain.ConfigPattern) || served(mux, "PUT /_baori/v1/nowhere") {
		t.Fatal("served found a route nothing mounted")
	}
}
