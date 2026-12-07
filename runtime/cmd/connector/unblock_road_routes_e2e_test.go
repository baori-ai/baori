package main

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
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
)

// @obligation AC-70
// TestAC70WithNoTrustPolicyAStatementForThisServerAppliesAndAPolicyArrivingLaterAddsTheProject proves the wired
// audience is read per statement: before any trust policy the server alone is compared, so a statement for this server
// applies whatever project it names and one for another server is refused; once the first policy is installed its
// project is compared too, so a statement for another project is refused and one for the policy's project applies.
func TestAC70WithNoTrustPolicyAStatementForThisServerAppliesAndAPolicyArrivingLaterAddsTheProject(t *testing.T) {
	r := newUnblockRigWithNoPolicy(t, nil)
	here := serverid.Name(envFrom(r.env))
	otherProject := otherProjectID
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

// @obligation AC-70
// @obligation AC-90
// TestAC70AServerWithNoOriginTakesAStatementForItsEnrolledIDAndRefusesAnotherID proves the wired audience of a server
// with no BAORI_CONNECTOR_ORIGIN, so with no reported name: a statement addressed to the enrolled id the connector
// state holds applies, one addressed to another id or to a name is refused statement-audience-mismatch into observed
// state, and the project of the policy in force is still checked.
func TestAC70AServerWithNoOriginTakesAStatementForItsEnrolledIDAndRefusesAnotherID(t *testing.T) {
	r := newUnblockRigOver(t, nil, map[string]string{originSetting: ""})
	if err := r.parts.FirstPolicy(t.Context()); err != nil {
		t.Fatalf("the first policy was not installed: %v", err)
	}
	if name := serverid.Name(envFrom(r.env)); name != "" || r.server == "" {
		t.Fatalf("the rig has the name %q and the id %q, want no name and an id", name, r.server)
	}
	refused := func(audience egret.StatementAudience, checkpoint int64) {
		t.Helper()
		r.parts.Apply(t.Context(), egret.Reply{Statement: r.statementFor(t, audience, checkpoint)})
		if state, _ := r.store.Load(); state.Statement != nil {
			t.Fatalf("a statement for %+v was kept", audience)
		}
		if got := r.lastRefusal(t); got != chain.CodeStatementAudienceMismatch {
			t.Fatalf("a statement for %+v left %q in observed state", audience, got)
		}
	}
	refused(egret.StatementAudience{Project: r.project, Server: strings.Repeat("0", 64)}, 1)
	refused(egret.StatementAudience{Project: r.project, Server: "srv.example"}, 2)
	refused(egret.StatementAudience{Project: otherProjectID, Server: r.server}, 3)
	r.parts.Apply(t.Context(), egret.Reply{
		Statement: r.statementFor(t, egret.StatementAudience{Project: r.project, Server: r.server}, 4),
	})
	if state, _ := r.store.Load(); state.Statement == nil || state.Statement.Sequence != 4 {
		t.Fatalf("the statement for the enrolled id was not kept: %+v", state.Statement)
	}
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
