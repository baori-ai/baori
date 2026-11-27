package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/pages"
)

// The two releases the pull test keeps as having run live in staging: A first, B serving now.
const (
	releaseA = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	releaseB = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// The request document fields and settings the wired tests name more than once.
const (
	docEnvironment = "environment"
	docExpires     = "expires_at"
	docIssued      = "issued_at"
	docContract    = "contract_version"
	docSequence    = "sequence"
	loopbackAddr   = "127.0.0.1:0"
	builderSetting = "BAORI_BUILDER_REGISTRY"
	builderAddr    = "registry.npmjs.org:443"
	docRelease     = "release_digest"
	docPolicy      = "policy_digest"
	docBundle      = "release_bundle"
	keyLabel       = "Laptop"
	docServing     = "serving_release_digest"
)

// liveEnvelope is a desired-state envelope of a release at a sequence in staging, as the apply pipeline keeps one.
func liveEnvelope(t *testing.T, key signingKey, release string, sequence int64) []byte {
	t.Helper()
	payload, _ := json.Marshal(map[string]any{
		docEnvironment: stagingEnv, docRelease: release, docSequence: sequence,
	})
	return envelopeOf(t, dsse.PayloadTypeC9DesiredState, payload, key)
}

// keepLive writes a release into the apply pipeline's folder of uploads that ran live.
func keepLive(t *testing.T, dir string, envelope []byte) {
	t.Helper()
	var desired struct {
		Release string `json:"release_digest"`
	}
	_ = json.Unmarshal(egretPayload(envelope), &desired)
	raw, _ := json.Marshal(map[string]any{
		"envelope": envelope, docBundle: []byte("release bundle"), "received_at": testNow().Add(-time.Hour),
	})
	folder := filepath.Join(dir, "road-releases")
	name := strings.TrimPrefix(desired.Release, "sha256:") + ".json"
	if os.MkdirAll(folder, 0o700) != nil || os.WriteFile(filepath.Join(folder, name), raw, 0o600) != nil {
		t.Fatal("keeping a live release")
	}
}

// egretPayload is the payload of a DSSE envelope.
func egretPayload(envelope []byte) []byte {
	var held dsse.Envelope
	_ = json.Unmarshal(envelope, &held)
	payload, _ := dsse.StrictBase64(held.Payload)
	return payload
}

// signedRequest is a request document signed by key as a Sigstore bundle.
func signedRequest(kind dsse.PayloadType, doc map[string]any, key signingKey) []byte {
	payload, _ := json.Marshal(doc)
	return bundleOf(kind, payload, key)
}

// @obligation AC-21 AC-25 AC-41 EF-21
// TestEF21AC25APulledReleaseCannotBeRolledBackToOnTheWiredRoad proves through the real wiring, with release B serving
// and A kept live before it, that a person-signed pull of A is stored, audited and listed, and a rollback to A pinned
// to B is then refused with rollback-target-pulled.
func TestEF21AC25APulledReleaseCannotBeRolledBackToOnTheWiredRoad(t *testing.T) {
	key := newSigningKey(t)
	serving := liveEnvelope(t, key, releaseB, 2)
	r := newRoadRigWith(t, nil, &egret.Held{DesiredToken: string(serving)})
	keepLive(t, r.dir, liveEnvelope(t, key, releaseA, 1))
	keepLive(t, r.dir, serving)
	issued, expires := testNow().Format(time.RFC3339), testNow().Add(4*time.Minute).Format(time.RFC3339)
	pull := map[string]any{
		docEnvironment: stagingEnv, docRelease: releaseA, docServing: releaseB,
		docIssued: issued, docExpires: expires, docPolicy: r.first.Digest, docContract: "1",
	}
	got := r.call(t, http.MethodPut, "/_baori/v1/releases/"+releaseA+"/pull", dsse.BundleMediaType,
		signedRequest(dsse.PayloadTypePullRequest, pull, r.one))
	if got.status != http.StatusCreated || !strings.Contains(got.body, "pull_request_digest") {
		t.Fatalf("a person-signed pull answered %+v", got)
	}
	listed := r.call(t, http.MethodGet, "/_baori/v1/environments/"+stagingEnv+"/approved", "", nil)
	if listed.status != http.StatusOK || strings.Count(listed.body, "pulled_at") != 1 {
		t.Fatalf("the approved listing answered %+v", listed)
	}
	rollback := map[string]any{
		docEnvironment: stagingEnv, "target_release_digest": releaseA, docSequence: 1, docIssued: issued,
		docExpires: expires, docServing: releaseB, docPolicy: r.first.Digest,
		docContract: "1",
	}
	got = r.call(t, http.MethodPut, "/_baori/v1/environments/"+stagingEnv+"/rollback", dsse.BundleMediaType,
		signedRequest(dsse.PayloadTypeRollbackRequest, rollback, r.one))
	if got.status != http.StatusConflict || got.code != chain.CodeRollbackTargetPulled {
		t.Fatalf("a rollback to the pulled release answered %+v", got)
	}
	if audit := r.audited(t); !strings.Contains(audit, "pull-accepted") || !strings.Contains(audit, r.one.id) {
		t.Fatalf("the pull was not audited with its signer: %s", audit)
	}
}

// @obligation AC-16 EF-21
// TestEF21AC16TheNamesPageFrameHeaderFollowsTheEgretOriginOnTheWiredRoad proves through the real wiring that the
// names page may be framed by the one https origin BAORI_EGRET_ORIGIN names, and by nobody when it is unset or not
// one https origin.
func TestEF21AC16TheNamesPageFrameHeaderFollowsTheEgretOriginOnTheWiredRoad(t *testing.T) {
	framed := newRoadRig(t).call(t, http.MethodGet, "/_baori/v1/view", "", nil)
	policy := framed.header.Get("Content-Security-Policy")
	if framed.status != http.StatusOK || !strings.Contains(policy, "frame-ancestors "+egretOrigin+";") ||
		framed.header.Get("X-Frame-Options") != "" {
		t.Fatalf("the names page with an origin set answered %d %v", framed.status, framed.header)
	}
	for _, value := range []string{"", "https://a.example.test https://b.example.test", "http://egret.example.test"} {
		got := newRoadRigWith(t, map[string]string{egretOriginSetting: value}, nil).
			call(t, http.MethodGet, "/_baori/v1/view", "", nil)
		if !strings.Contains(got.header.Get("Content-Security-Policy"), "frame-ancestors 'none'") ||
			got.header.Get("X-Frame-Options") != "DENY" {
			t.Errorf("the names page with origin %q answered %v", value, got.header)
		}
	}
}

// @obligation AC-19 EF-21
// TestEF21AC19ThePageFooterShowsTheBrandTheSettingNames proves through the real wiring that BAORI_BRAND picks the
// footer's product from the fixed list, and an unset or unknown value shows Baori by Eliyce alone.
func TestEF21AC19ThePageFooterShowsTheBrandTheSettingNames(t *testing.T) {
	t.Cleanup(func() { pages.Configure(pages.Options{}) })
	for brand, want := range map[string]string{
		"egret": "<span data-brand>Egret</span> with Baori by Eliyce", "": "<p>Baori by Eliyce</p>",
		"<b>unknown</b>": "<p>Baori by Eliyce</p>",
	} {
		got := newRoadRigWith(t, map[string]string{brandSetting: brand}, nil).
			call(t, http.MethodGet, "/_baori/v1/passkeys/new", "", nil)
		if got.status != http.StatusOK || !strings.Contains(got.body, want) || strings.Contains(got.body, "<b>") {
			t.Errorf("brand %q answered %d: %s", brand, got.status, got.body)
		}
	}
}
