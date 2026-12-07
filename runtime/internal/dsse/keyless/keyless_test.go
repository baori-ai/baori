package keyless_test

import (
	"context"
	"errors"
	"maps"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
)

const (
	workflowURI = "https://github.com/sigstore/sigstore-js/.github/workflows/release.yml@refs/heads/main"
	provenance  = "keyless/sigstore-js-2.0.0-provenance.sigstore.json"
	inToto      = dsse.PayloadType("application/vnd.in-toto+json")
	mainRef     = "refs/heads/main"
	pushTrigger = "push"
)

// pinned is the exact identity of the recorded sigstore-js 2.0.0 provenance bundle.
func pinned() keyless.Identity {
	return keyless.Identity{
		Issuer:     "https://token.actions.githubusercontent.com",
		SubjectURI: workflowURI,
		Claims: map[string]string{
			"1.3.6.1.4.1.57264.1.9":                 workflowURI,
			"1.3.6.1.4.1.57264.1.12":                "https://github.com/sigstore/sigstore-js",
			"1.3.6.1.4.1.57264.1.14":                mainRef,
			keyless.SourceRepositoryIdentifier:      "495574555",
			keyless.SourceRepositoryOwnerIdentifier: "71096353",
		},
	}
}

func verifyAt(
	t *testing.T, root *keyless.TrustedRoot, id keyless.Identity, now time.Time, bundle []byte,
) ([]byte, string) {
	t.Helper()
	payload, err := keyless.NewVerifier(root, id, func() time.Time { return now }).Verify(bundle, inToto)
	code := codeOf(t, err)
	if code != "" && payload != nil {
		t.Errorf("a refusal returned payload bytes")
	}
	return payload, code
}

// blockNetwork makes every HTTP request and DNS lookup fail and counts the attempts.
func blockNetwork(t *testing.T) *atomic.Int32 {
	t.Helper()
	var calls atomic.Int32
	transport, resolver := http.DefaultTransport, net.DefaultResolver
	http.DefaultTransport = roundTripper(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return nil, errors.New("the network is blocked in this test")
	})
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
		calls.Add(1)
		return nil, errors.New("the network is blocked in this test")
	}}
	t.Cleanup(func() { http.DefaultTransport, net.DefaultResolver = transport, resolver })
	return &calls
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// @obligation AC-22
func TestKeylessVerifiesOffline(t *testing.T) {
	calls := blockNetwork(t)
	shipped, err := keyless.Shipped()
	if err != nil {
		t.Fatalf("AC-22 loading the shipped root: %v", err)
	}
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	payload, code := verifyAt(t, shipped, pinned(), now, readKitFile(t, provenance))
	if code != "" || len(payload) == 0 {
		t.Fatalf("AC-22: got %q, want the recorded bundle verified against the shipped root", code)
	}
	if n := calls.Load(); n != 0 {
		t.Errorf("AC-22: verification made %d network calls, want none", n)
	}
	runKitCases(t, "keyless-accept")
}

// TestIdentityIsExact also proves, for AC-62, that the flag for CircleCI and Buildkite never lets a GitHub pin
// go without the claims 1.15 and 1.17.
//
// @obligation AC-28
func TestIdentityIsExact(t *testing.T) {
	root := loadRoot(t, "roots/current.json")
	bundle := readKitFile(t, provenance)
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	repo, owner := keyless.SourceRepositoryIdentifier, keyless.SourceRepositoryOwnerIdentifier
	const workflow, ref = "1.3.6.1.4.1.57264.1.9", "1.3.6.1.4.1.57264.1.14"
	nameOnly, mismatch := dsse.CodeIdentityNameOnly, dsse.CodeIdentityMismatch
	cases := map[string]struct {
		change func(*keyless.Identity)
		want   dsse.Code
	}{
		"1.15 differs":    {func(id *keyless.Identity) { id.Claims[repo] = "1" }, nameOnly},
		"1.17 differs":    {func(id *keyless.Identity) { id.Claims[owner] = "1" }, nameOnly},
		"pin omits 1.15":  {func(id *keyless.Identity) { delete(id.Claims, repo) }, nameOnly},
		"pin omits 1.17":  {func(id *keyless.Identity) { delete(id.Claims, owner) }, nameOnly},
		"other issuer":    {func(id *keyless.Identity) { id.Issuer = "https://gitlab.com" }, mismatch},
		"issuer prefix":   {func(id *keyless.Identity) { id.Issuer = "https://token.actions" }, mismatch},
		"no issuer":       {func(id *keyless.Identity) { id.Issuer = "" }, mismatch},
		"subject prefix":  {func(id *keyless.Identity) { id.SubjectURI = workflowURI[:39] }, mismatch},
		"subject pattern": {func(id *keyless.Identity) { id.SubjectURI = "https://github.com/sigstore/*" }, mismatch},
		"other workflow":  {func(id *keyless.Identity) { id.Claims[workflow] += "x" }, mismatch},
		"claim prefix":    {func(id *keyless.Identity) { id.Claims[ref] = "refs/heads/" }, mismatch},
		"claim not there": {func(id *keyless.Identity) { id.Claims["1.3.6.1.4.1.57264.1.99"] = "x" }, mismatch},
		"mismatch first":  {func(id *keyless.Identity) { id.Issuer, id.Claims[repo] = "x", "1" }, mismatch},
		"flag, no ids": {func(id *keyless.Identity) {
			id.SubjectPinsIDs = true
			delete(id.Claims, repo)
			delete(id.Claims, owner)
		}, nameOnly},
	}
	for name, c := range cases {
		id := pinned()
		id.Claims = maps.Clone(id.Claims)
		c.change(&id)
		if _, code := verifyAt(t, root, id, now, bundle); code != string(c.want) {
			t.Errorf("AC-28 %s: got %q, want %q", name, code, c.want)
		}
	}
	runKitCases(t, "keyless-repository-id-differs", "keyless-owner-id-differs", "keyless-pin-omits-ids",
		"keyless-other-issuer", "keyless-other-workflow", "keyless-subject-prefix-only")
}

func TestKeylessRefusesByName(t *testing.T) {
	root := loadRoot(t, "roots/current.json")
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	cases := map[string]struct {
		bundle []byte
		want   dsse.Code
	}{
		"not JSON":      {[]byte("not a bundle"), dsse.CodeMalformedEnvelope},
		"empty object":  {[]byte("{}"), dsse.CodeMalformedEnvelope},
		"invalid UTF-8": {[]byte{'{', 0xff, '}'}, dsse.CodeMalformedEnvelope},
		"compact JWS":   {[]byte("eyJhbGciOiJFUzI1NiJ9.e30.c2ln"), dsse.CodeJWSRefused},
		"DSSE envelope": {
			[]byte(`{"payloadType":"t","payload":"e30=","signatures":[{"sig":"AAAA"}]}`), dsse.CodeMalformedEnvelope,
		},
	}
	for name, c := range cases {
		if _, code := verifyAt(t, root, pinned(), now, c.bundle); code != string(c.want) {
			t.Errorf("%s: got %q, want %q", name, code, c.want)
		}
	}
	_, code := verifyAt(t, nil, pinned(), now, readKitFile(t, provenance))
	if code != string(dsse.CodeTrustedRootExpired) {
		t.Errorf("no root in force: got %q, want trusted-root-expired", code)
	}
	runKitCases(t, "keyless-changed-bytes", "keyless-wrong-payload-type")
}

// @obligation AC-504
func TestAC504ABuildTriggerOnTheListMatchesAndTheRefComparesExactly(t *testing.T) {
	root := loadRoot(t, "roots/current.json")
	bundle := readKitFile(t, provenance)
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	cases := map[string]struct {
		ref   string
		anyOf map[string][]string
		want  dsse.Code
	}{
		"push on the list": {mainRef, map[string][]string{
			keyless.OIDBuildTrigger: {pushTrigger, "workflow_dispatch"},
		}, ""},
		"push alone": {mainRef, map[string][]string{keyless.OIDBuildTrigger: {pushTrigger}}, ""},
		"ref one-of": {mainRef, map[string][]string{keyless.OIDSourceRepositoryRef: {mainRef}}, ""},
		"other ref":  {"refs/heads/dev", map[string][]string{keyless.OIDBuildTrigger: {"push"}}, dsse.CodeIdentityMismatch},
		"ref prefix": {"refs/heads/ma", map[string][]string{keyless.OIDBuildTrigger: {"push"}}, dsse.CodeIdentityMismatch},
	}
	for name, c := range cases {
		id := pinned()
		id.Claims = maps.Clone(id.Claims)
		id.Claims[keyless.OIDSourceRepositoryRef] = c.ref
		id.AnyOf = c.anyOf
		if _, code := verifyAt(t, root, id, now, bundle); code != string(c.want) {
			t.Errorf("AC-504 %s: got %q, want %q", name, code, c.want)
		}
	}
}

// TestAC505ABuildTriggerOffTheListOrAMissingExtensionIsRefused also leaves out the deployment environment extension,
// which is not on the recorded certificate.
//
// @obligation AC-505
func TestAC505ABuildTriggerOffTheListOrAMissingExtensionIsRefused(t *testing.T) {
	root := loadRoot(t, "roots/current.json")
	bundle := readKitFile(t, provenance)
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	const deploymentEnvironment = "1.3.6.1.4.1.57264.1.23"
	cases := map[string]map[string][]string{
		"pull_request only":   {keyless.OIDBuildTrigger: {"pull_request"}},
		"empty list":          {keyless.OIDBuildTrigger: {}},
		"no list":             {keyless.OIDBuildTrigger: nil},
		"other case":          {keyless.OIDBuildTrigger: {"Push"}},
		"prefix":              {keyless.OIDBuildTrigger: {"pus"}},
		"missing extension":   {deploymentEnvironment: {"production", ""}},
		"one of two mismatch": {keyless.OIDBuildTrigger: {pushTrigger}, keyless.OIDSourceRepositoryRef: {"refs/heads/dev"}},
	}
	for name, anyOf := range cases {
		id := pinned()
		id.AnyOf = anyOf
		if _, code := verifyAt(t, root, id, now, bundle); code != string(dsse.CodeIdentityMismatch) {
			t.Errorf("AC-505 %s: got %q, want identity-mismatch", name, code)
		}
	}
}
