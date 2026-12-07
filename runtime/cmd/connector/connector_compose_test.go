//go:build dockerproofs

package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/gate"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// The two compose scenarios of the final Docker check (NFR-5, UE-38). Each brings the connector profile up from
// nothing and takes it down with its volumes, so the lead runs them one at a time:
//
//	cd runtime && go test -tags dockerproofs -count=1 -run '^TestComposeLaptopRoadWithNoEgret$' ./cmd/connector
//	cd runtime && go test -tags dockerproofs -count=1 -run '^TestComposeProductionGoLive$' ./cmd/connector
//
// Both push the agent image to BAORI_TEST_IMAGE_REGISTRY, the image registry of npm run test:dockerproofs.

// @obligation UE-38
// @obligation AC-41
// TestComposeLaptopRoadWithNoEgret is the laptop road with no Egret: the stand-in serves no statement and nothing
// reaches the connector through it. The connector is installed with the first policy; the people document of staging
// is PUT; a desired state for an image-target release, signed with the laptop's test key, is PUT to staging and goes
// live; a second release goes live after it. A rollback request signed by a fake Touch ID presence key names the first
// release: it runs again with no rebuild and is serving. The same rollback sent again is refused as not serving, and
// one signed now that names the first release answers already running and changes nothing.
//
//nolint:gocyclo,funlen // one scenario, read top to bottom
func TestComposeLaptopRoadWithNoEgret(t *testing.T) {
	keys := newRoadKeys(t)
	first := signed(t, keys.policy(), keys.one)
	image := agentImage(t)
	p := bringUp(t, stagingEnv, first)
	server := serverOf(t, stagingEnv)

	people := peoplePayload()
	put := roadCall(t, http.MethodPut, "/_baori/v1/people/"+chain.DigestOf(people), dsse.BundleMediaType,
		bundleOf(dsse.PayloadTypePeopleDocument, people, keys.test))
	if put.status != http.StatusCreated || put.header.Get(digestHeader) != first.Digest {
		t.Fatalf("the people document answered %+v\n%s", put, p.logs())
	}
	releases, previous := [2]string{}, ""
	for i := range releases {
		release := releaseOf(t, releaseSpec{sequence: int64(i + 1), policy: first.Digest, image: image, previous: previous})
		bundle := bundleOf(dsse.PayloadTypeRelease, release, keys.test)
		up := desiredFor(t, keys.test, desiredSpec{
			environment: stagingEnv, server: server, sequence: int64(i + 1), policy: first, release: release,
			bundle: bundle, image: image,
		})
		live := roadCall(t, http.MethodPut, "/_baori/v1/environments/staging/desired", desiredType, up)
		if live.status != http.StatusCreated || !strings.Contains(live.body, `"stage":"live"`) {
			t.Fatalf("release %d answered %+v\n%s", i+1, live, p.logs())
		}
		releases[i] = chain.DigestOf(release)
		previous = releases[i]
	}
	if serving := servedRelease(t, stagingEnv); serving != releases[1] {
		t.Fatalf("the second release is not serving: %s", serving)
	}

	rollback := rollbackOf(t, keys.one, first.Digest, stagingEnv, releases[1], releases[0], 1)
	back := roadCall(t, http.MethodPut, "/_baori/v1/environments/staging/rollback", dsse.BundleMediaType, rollback)
	if back.status != http.StatusOK || !strings.Contains(back.body, `"stage":"live"`) {
		t.Fatalf("the rollback to the first release answered %+v\n%s", back, p.logs())
	}
	if serving := servedRelease(t, stagingEnv); serving != releases[0] {
		t.Fatalf("the rollback did not put the first release back: %s", serving)
	}
	stale := roadCall(t, http.MethodPut, "/_baori/v1/environments/staging/rollback", dsse.BundleMediaType, rollback)
	if !strings.Contains(stale.body, `"code":"rollback-not-serving"`) {
		t.Fatalf("the rollback sent again, signed while the second release served, answered %+v", stale)
	}
	repeat := rollbackOf(t, keys.one, first.Digest, stagingEnv, releases[0], releases[0], 2)
	again := roadCall(t, http.MethodPut, "/_baori/v1/environments/staging/rollback", dsse.BundleMediaType, repeat)
	if again.status != http.StatusOK || !strings.Contains(again.body, `"already_running":true`) {
		t.Fatalf("the repeated rollback answered %+v", again)
	}
	if serving := servedRelease(t, stagingEnv); serving != releases[0] {
		t.Fatalf("the repeated rollback changed what serves: %s", serving)
	}
	if state := p.observed(t, func(egret.ObservedState) bool { return true }); state.Statement != nil {
		t.Fatalf("a statement arrived with no Egret in the road: %+v", state.Statement)
	}
}

// @obligation UE-38
// @obligation AC-41
// TestComposeProductionGoLive is the production Go live: a production desired state whose release is co-signed by
// two Touch ID presence keys and whose approval statement is signed by one waits pending with golive-no-passkey. The
// person's software ES256 passkey is enrolled with the 10-minute code the server command prints, and confirms the
// release on the Go live page, which carries the footer; the release then runs and serves. An Egret statement the
// stand-in then sends is recorded and changes nothing that runs.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestComposeProductionGoLive(t *testing.T) {
	keys := newRoadKeys(t)
	first := signed(t, keys.policy(), keys.one)
	image := agentImage(t)
	p := bringUp(t, gate.Production, first)
	server := serverOf(t, gate.Production)

	release := releaseOf(t, releaseSpec{sequence: 1, policy: first.Digest, image: image})
	digest := chain.DigestOf(release)
	up := desiredFor(t, keys.one, desiredSpec{
		environment: gate.Production, server: server, sequence: 1, policy: first, release: release, image: image,
		bundle:   bundleOf(dsse.PayloadTypeRelease, release, keys.one, keys.two),
		approval: approvalOf(t, keys.one, 1, first.Digest, release),
	})
	waiting := roadCall(t, http.MethodPut, "/_baori/v1/environments/production/desired", desiredType, up)
	if waiting.status != http.StatusAccepted || waiting.code != chain.CodeGoLiveNoPasskey {
		t.Fatalf("the production release did not wait for its Go live confirmation: %+v\n%s", waiting, p.logs())
	}

	passkey := enrolPasskey(t, p, personOne)
	page := roadCall(t, http.MethodGet, "/_baori/v1/go-live/"+digest, "", nil)
	if page.status != http.StatusOK || !strings.Contains(page.body, footer) || !strings.Contains(page.body, digest) {
		t.Fatalf("the Go live page answered %d: %s", page.status, page.body)
	}
	confirmed := passkey.post(t, "/_baori/v1/go-live/"+digest, seams.PurposeGoLive, digest,
		url.Values{"digest": {digest}})
	if confirmed.status != http.StatusOK || !strings.Contains(confirmed.body, footer) {
		t.Fatalf("the Go live confirmation answered %d: %s", confirmed.status, confirmed.body)
	}
	if serving := untilServing(t, gate.Production, digest); serving != digest {
		t.Fatalf("the confirmed release did not run: %s\n%s", serving, p.logs())
	}

	p.mode(t, "good")
	state := p.observed(t, func(o egret.ObservedState) bool { return o.Statement != nil })
	if state.Statement.Sequence == 0 || servedRelease(t, gate.Production) != digest {
		t.Fatalf("the statement was not recorded or changed what runs: %+v", state.Statement)
	}
}

// roadKeys are the laptop's silent test key and two fake Touch ID presence keys, one per person.
type roadKeys struct {
	test, one, two signingKey
}

func newRoadKeys(t *testing.T) roadKeys {
	t.Helper()
	return roadKeys{test: newSigningKey(t), one: newSigningKey(t), two: newSigningKey(t)}
}

// policy is the first trust policy: the two presence keys of policyWith and the test key, silent and test scope only,
// of the first person.
func (k roadKeys) policy() contract.TrustPolicy {
	policy := policyWith(1, "", k.one, k.two)
	policy.Keys = append(policy.Keys, contract.TrustPolicyKeysItem{
		AddedAt: policy.Keys[0].AddedAt, Algorithm: "ecdsa-p256-sha256", KeyID: contract.Digest(k.test.id),
		Label: "Test key", Person: personOne, Presence: false, PublicKey: k.test.spki,
		Scope: []string{chain.ScopeTest}, Store: "software",
	})
	return policy
}

// roadCall sends one request to the connector's public listener from outside the containers.
func roadCall(t *testing.T, method, path, contentType string, body []byte) reply {
	t.Helper()
	request, _ := http.NewRequestWithContext(t.Context(), method, publicURL+path, bytes.NewReader(body))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = answer.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(answer.Body, 1<<20))
	got := reply{status: answer.StatusCode, header: answer.Header, body: string(raw)}
	var coded struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(raw, &coded)
	got.code = coded.Code
	return got
}

// servedRelease is the release digest the approved list marks serving for an environment, empty for none.
func servedRelease(t *testing.T, environment string) string {
	t.Helper()
	got := roadCall(t, http.MethodGet, "/_baori/v1/environments/"+environment+"/approved", "", nil)
	var list struct {
		Releases []struct {
			ReleaseDigest string `json:"release_digest"`
			Serving       bool   `json:"serving"`
		} `json:"releases"`
	}
	if got.status != http.StatusOK || json.Unmarshal([]byte(got.body), &list) != nil {
		t.Fatalf("the approved releases answered %+v", got)
	}
	for _, release := range list.Releases {
		if release.Serving {
			return release.ReleaseDigest
		}
	}
	return ""
}

// serverOf is this server's id as every road reply names it in its Baori-Server header, the id a desired state names.
func serverOf(t *testing.T, environment string) string {
	t.Helper()
	got := roadCall(t, http.MethodGet, "/_baori/v1/environments/"+environment+"/approved", "", nil)
	server := got.header.Get(chain.ServerHeader)
	if len(server) != 64 {
		t.Fatalf("the connector named no server id: %+v", got)
	}
	return server
}

// untilServing waits, bounded, for a release confirmed on the Go live page to serve: the page runs it as it answers.
func untilServing(t *testing.T, environment, digest string) string {
	t.Helper()
	deadline := time.Now().Add(waitWithin)
	for {
		serving := servedRelease(t, environment)
		if serving == digest || time.Now().After(deadline) {
			return serving
		}
		select {
		case <-t.Context().Done():
			return serving
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// desiredSpec is one desired state the laptop sends: its environment, the server it is for, its sequence and policy,
// the release payload with its bundle and, for production, the approval bundle, and the image digest of the release's
// target.
type desiredSpec struct {
	environment string
	server      string
	sequence    int64
	policy      chain.Signed
	release     []byte
	bundle      []byte
	approval    []byte
	image       string
}

// desiredFor is a desired-state upload as baori release sends it, signed by key: the trusted root it names is the
// shipped Sigstore root (ruling 3), the image is the release's target, and the actions write the config and report.
func desiredFor(t *testing.T, key signingKey, d desiredSpec) []byte {
	t.Helper()
	root, err := keyless.Shipped()
	if err != nil {
		t.Fatalf("reading the shipped trusted root: %v", err)
	}
	registry, _, _ := strings.Cut(agentRepository(), "/")
	digest := chain.DigestOf(d.release)
	payload, err := json.Marshal(egret.DesiredState{
		Environment: d.environment, Server: d.server, ReleaseDigest: digest,
		SigstoreBundleRef: egret.BundleRef{Digest: chain.DigestOf(d.bundle), MediaType: dsse.BundleMediaType},
		TargetPlatform:    targetPlatform,
		TrustPolicy:       egret.TrustPolicyRef{Digest: d.policy.Digest, Sequence: sequenceOf(t, d.policy)},
		TrustedRootRef: egret.RootRef{
			Serial: root.Serial(), ExpiresAt: root.ExpiresAt().UTC().Format(time.RFC3339), Digest: root.Digest(),
		},
		ImageDigest: d.image, Registry: registry, ProjectionHash: digest,
		ConfigVersion: "r" + time.Now().UTC().Format("150405.000"), PolicyVersion: "1", SnapshotVersion: "1",
		Actions:         []egret.Action{egret.ActionWriteConfig, egret.ActionHealth, egret.ActionReport},
		Freshness:       egret.NewFreshness(time.Now().UTC(), egret.MaxLifetime, d.sequence),
		ContractVersion: egret.ContractVersion,
	})
	if err != nil {
		t.Fatal(err)
	}
	body := map[string]any{
		"desired": json.RawMessage(envelopeOf(t, dsse.PayloadTypeC9DesiredState, payload, key)),
		docBundle: base64.StdEncoding.EncodeToString(d.bundle),
	}
	if d.approval != nil {
		body["approval_bundle"] = base64.StdEncoding.EncodeToString(d.approval)
	}
	raw, _ := json.Marshal(body)
	return raw
}

// rollbackOf is a rollback request bundle as baori rollback sends it, signed by a presence key: it names the release
// serving when the person signed and expires five minutes after it was issued.
func rollbackOf(t *testing.T, key signingKey, policy, environment, serving, target string, sequence int64) []byte {
	t.Helper()
	now := time.Now().UTC()
	payload, err := json.Marshal(contract.RollbackRequest{
		ContractVersion: egret.ContractVersion, Environment: environment,
		IssuedAt:     contract.UtcTime(now.Format(time.RFC3339)),
		ExpiresAt:    contract.UtcTime(now.Add(5 * time.Minute).Format(time.RFC3339)),
		PolicyDigest: contract.Digest(policy), Sequence: sequence,
		ServingReleaseDigest: contract.Digest(serving), TargetReleaseDigest: contract.Digest(target),
	})
	if err != nil {
		t.Fatal(err)
	}
	return bundleOf(dsse.PayloadTypeRollbackRequest, payload, key)
}

// sequenceOf reads the sequence of a signed policy.
func sequenceOf(t *testing.T, policy chain.Signed) int64 {
	t.Helper()
	var read struct {
		Sequence int64 `json:"sequence"`
	}
	if err := json.Unmarshal(policy.Payload, &read); err != nil {
		t.Fatalf("reading the policy sequence: %v", err)
	}
	return read.Sequence
}
