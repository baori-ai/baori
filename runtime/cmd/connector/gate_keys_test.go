package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/connector/egretpins"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/location"
)

const operationsPath = locationPath + "/operations"

// published is BAORI_EGRET_GATE_KEYS as Egret shows it for these keys.
func published(t *testing.T, keys ...signingKey) string {
	t.Helper()
	records := []map[string]string{}
	for _, key := range keys {
		der, err := base64.StdEncoding.DecodeString(key.spki)
		if err != nil {
			t.Fatal(err)
		}
		records = append(records, map[string]string{
			"kid": key.id, "alg": "ecdsa-p256-sha256", "pub": base64.RawURLEncoding.EncodeToString(der),
		})
	}
	raw, err := json.Marshal(records)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// restarted starts the whole connector again over the rig's folder with these gate keys and the AWS driver on the fake
// AWS, and gives its public address.
func (r *keyRig) restarted(t *testing.T, gateKeys string) (string, error) {
	t.Helper()
	values := maps.Clone(r.env)
	maps.Copy(values, r.base)
	values[locationCompanySetting], values[egretpins.GateKeysSetting] = placeCompany, gateKeys
	var public string
	listen := func(addr string) (net.Listener, error) {
		listener, err := listenTCP(addr)
		if err == nil {
			t.Cleanup(func() { _ = listener.Close() })
			public = "http://" + listener.Addr().String()
		}
		return listener, err
	}
	w := wiring{clock: chainClock{}, log: &bytes.Buffer{}, ctx: t.Context(), listen: listen}
	_, err := w.wire(egret.Settings{Env: envFrom(values), Store: r.store, Environment: stagingEnv})
	return public, err
}

// @obligation AC-76
func TestAC76AGateKeyUsedElsewhereOrAThirdOneStopsTheStart(t *testing.T) {
	r := newKeyRig(t)
	document := signingKey{id: "egret-1", private: r.document, spki: r.env[docSetting]}
	for name, keys := range map[string]string{
		"a key Egret signs documents with": published(t, document),
		"a key of the trust policy":        published(t, r.one),
		"a policy key beside a good one":   published(t, newSigningKey(t), r.two),
		"three keys":                       published(t, newSigningKey(t), newSigningKey(t), newSigningKey(t)),
		"no list":                          "not a list",
	} {
		_, err := r.restarted(t, keys)
		if err == nil || !strings.Contains(err.Error(), egretpins.GateKeysSetting) {
			t.Errorf("AC-76 %s: the start gave %v, want a refusal that names the setting", name, err)
		}
	}
	for name, keys := range map[string]string{
		"no gate key": "", "one": published(t, newSigningKey(t)), "two": published(t, newSigningKey(t), newSigningKey(t)),
	} {
		if _, err := r.restarted(t, keys); err != nil {
			t.Errorf("AC-76 %s: the connector did not start: %v", name, err)
		}
	}
}

// wake is a signed request to wake staging's database.
func (r *keyRig) wake(t *testing.T, key signingKey, nonce string) []byte {
	t.Helper()
	now := testNow()
	raw, err := json.Marshal(map[string]any{
		"operation": location.OpDatabaseWake, "server": r.server, "location": placeName, docEnvironment: stagingEnv,
		"idempotency_key": "wish-" + nonce, docNonce: nonce, docIssued: now.Format(time.RFC3339),
		"expires_at": now.Add(300 * time.Second).Format(time.RFC3339), docContract: "1",
	})
	if err != nil {
		t.Fatal(err)
	}
	return bundleOf(dsse.PayloadTypeGateRequest, raw, key)
}

// gateKeyCase is one PUT of a signed document to a route.
type gateKeyCase struct {
	name, path, media string
	body              []byte
}

// everyOtherRoute is a document of each other signed route, signed with a key.
func (r *keyRig) everyOtherRoute(t *testing.T, key signingKey) []gateKeyCase {
	t.Helper()
	policy := signed(t, policyWith(2, r.first.Digest, r.one, r.two, key), key)
	desired := desiredUpload(t, key, desiredDoc(r.first, r.server, 1, releaseOne))
	people, request := peoplePayload(), locationRequestWith(t, "Zx8q2v7mF0xYp3LkT9wZbbbb")
	environment, media := "/_baori/v1/environments/"+stagingEnv, dsse.BundleMediaType
	by := func(kind dsse.PayloadType, payload []byte) []byte { return bundleOf(kind, payload, key) }
	return []gateKeyCase{
		{"deploy", environment + "/desired", desiredType, desired},
		{"gate deploy", deployPath, desiredType, desired},
		{"policy", "/_baori/v1/policies/" + policy.Digest, media, policy.Bundle},
		{"rollback", environment + "/rollback", media, by(dsse.PayloadTypeRollbackRequest, []byte("{}"))},
		{"pull", "/_baori/v1/releases/" + releaseOne + "/pull", media, by(dsse.PayloadTypePullRequest, []byte("{}"))},
		{"people", "/_baori/v1/people/" + chain.DigestOf(people), media, by(dsse.PayloadTypePeopleDocument, people)},
		{
			"config version", environment + "/config", media,
			by(dsse.PayloadTypeConfigVersion, configVersion(t, agentRefund, 1)),
		},
		{"create", locationPath, media, by(dsse.PayloadTypeLocationRequest, request)},
		{"attach", strings.TrimSuffix(deployPath, "/desired"), media, by(dsse.PayloadTypeLocationRequest, request)},
	}
}

// The gate key opens the operations route of the served connector and no other one: a deploy, on the server and at the
// gate, a policy, a rollback, a pull, a people document, a config version, a location create and an attach it signed
// are each signer-not-trusted, and AWS is never called.
//
// @obligation AC-77
func TestAC77EgretsGateKeyOpensTheOperationsRouteAndNoOther(t *testing.T) {
	r, gate := newKeyRig(t), newSigningKey(t)
	base, err := r.restarted(t, published(t, gate))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range r.everyOtherRoute(t, gate) {
		got := sendTo(t, base, http.MethodPut, c.path, map[string]string{typeHeader: c.media}, c.body)
		if got.status != http.StatusForbidden || got.code != chain.CodeSignerNotTrusted {
			t.Errorf("AC-77 %s answered %d %s, want signer-not-trusted", c.name, got.status, got.body)
		}
	}
	if calls := r.cloud.seen(""); len(calls) != 0 {
		t.Fatalf("AC-77 AWS was called %v", calls)
	}
	ask := func(key signingKey, nonce string) reply {
		headers := map[string]string{typeHeader: dsse.BundleMediaType}
		return sendTo(t, base, http.MethodPost, operationsPath, headers, r.wake(t, key, nonce))
	}
	stranger, ours := ask(newSigningKey(t), "stranger-0123456789abcd"), ask(gate, "ours-0123456789abcdefgh")
	if stranger.code != chain.CodeSignerNotTrusted || ours.code == chain.CodeSignerNotTrusted ||
		len(r.cloud.seen("AssumeRole")) != 1 {
		t.Fatalf("the operations route answered a stranger %s and the gate key %s after %v", stranger.body, ours.body,
			r.cloud.seen(""))
	}
}
