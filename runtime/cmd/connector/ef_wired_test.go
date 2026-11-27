package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/runlog"
)

// runNonce is a run log read nonce of the allowed shape.
const runNonce = "wired-read-nonce-aaaaaaaaaaaa"

// wireRoad wires the connector for real through wire, with no install command policy files, so the first policy can
// only come over the policy route; extra settings are laid over the environment.
func wireRoad(t *testing.T, extra map[string]string, store egret.Store) (*roadRig, error) {
	t.Helper()
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(server.Close)
	values := connectorEnv(t, server, map[string]string{
		publicAddr: loopbackAddr, builderSetting: builderAddr,
	})
	maps.Copy(values, extra)
	var public string
	listen := func(addr string) (net.Listener, error) {
		listener, err := listenTCP(addr)
		if err == nil {
			t.Cleanup(func() { _ = listener.Close() })
			public = listener.Addr().String()
		}
		return listener, err
	}
	w := wiring{clock: chainClock{}, log: &bytes.Buffer{}, ctx: t.Context(), listen: listen}
	parts, err := w.wire(egret.Settings{Env: envFrom(values), Store: store, Environment: stagingEnv})
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(values["BAORI_CONNECTOR_STATE"])
	return &roadRig{wiredChain: wiredChain{parts: parts, public: public, dir: dir, env: values}}, nil
}

// audited is the chain audit log of a wired connector.
func (c wiredChain) audited(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(c.dir, "policies", auditFile))
	if err != nil {
		t.Fatalf("reading the audit log: %v", err)
	}
	return string(raw)
}

// @obligation AC-3 AC-4 AC-41 EF-21
// TestEF21AC3TheFirstPolicyEnrolsOnlyByTheSettingOnTheWiredRoute proves through the real wiring that a malformed
// BAORI_TRUST_POLICY_DIGEST stops the connector, an unset one refuses every first policy, a set one refuses any other
// policy and enrols the one it names once with an audit record, and a second first policy is then refused.
func TestEF21AC3TheFirstPolicyEnrolsOnlyByTheSettingOnTheWiredRoute(t *testing.T) {
	one, two := newSigningKey(t), newSigningKey(t)
	first, other := signed(t, policyWith(1, "", one, two), one), signed(t, policyWith(1, "", two), two)
	if _, err := wireRoad(t, map[string]string{trustDigestSetting: "sha256:NOT-HEX"}, &egret.MemoryStore{}); err == nil ||
		!strings.Contains(err.Error(), trustDigestSetting) {
		t.Fatalf("a malformed setting gave %v", err)
	}
	unset, err := wireRoad(t, nil, &egret.MemoryStore{})
	if err != nil {
		t.Fatal(err)
	}
	put := func(on *roadRig, policy chain.Signed) reply {
		return on.call(t, http.MethodPut, "/_baori/v1/policies/"+policy.Digest, dsse.BundleMediaType, policy.Bundle)
	}
	put(unset, first).is(t, http.StatusForbidden, chain.CodeFirstPolicyNoSetting, "no setting")
	r, err := wireRoad(t, map[string]string{trustDigestSetting: first.Digest}, &egret.MemoryStore{})
	if err != nil {
		t.Fatal(err)
	}
	put(r, other).is(t, http.StatusForbidden, chain.CodeFirstPolicyDigestMismatch, "another policy")
	put(r, first).is(t, http.StatusCreated, "", "the named first policy")
	put(r, first).is(t, http.StatusOK, "", "the same bytes again")
	put(r, other).is(t, http.StatusConflict, chain.CodeFirstPolicyAlreadyEnrolled, "a second first policy")
	if audit := r.audited(t); strings.Count(audit, "first-policy-enrolled") != 1 || !strings.Contains(audit, one.id) {
		t.Fatalf("the enrolment was not audited once with its signer: %s", audit)
	}
}

// @obligation AC-28 AC-41 EF-21
// TestEF21AC28TheRunLogIsReadSignedOnTheWiredRoad proves through the real wiring that a run the guard wrote to
// BAORI_RUN_LOG_DIR is answered to a read signed by a policy key, the nonce is spent, an unsigned read is refused, the
// read is audited, and a connector with no run log folder serves no run log route.
func TestEF21AC28TheRunLogIsReadSignedOnTheWiredRoad(t *testing.T) {
	runs := t.TempDir()
	writer := &runlog.Writer{Store: &runlog.Store{Dir: runs, Now: testNow}, Environment: stagingEnv}
	step := runlog.Step{
		Step: "fetch-refund", TraceID: "0123456789abcdef0123456789abcdef", At: testNow().Add(-time.Minute), Answer: "ok",
	}
	if err := writer.Record("run-1", testNow().Add(-2*time.Minute), step); err != nil {
		t.Fatal(err)
	}
	r := newRoadRigWith(t, map[string]string{runLogSetting: runs}, nil)
	claims := map[string]any{
		docEnvironment: stagingEnv, "limit": 10, docIssued: testNow().Format(time.RFC3339),
		docExpires: testNow().Add(4 * time.Minute).Format(time.RFC3339), "nonce": runNonce,
		docPolicy: r.first.Digest, docContract: "1",
	}
	payload, _ := json.Marshal(claims)
	read := bundleOf(dsse.PayloadTypeRunLogRead, payload, r.one)
	path := "/_baori/v1/environments/" + stagingEnv + "/run-log"
	got := r.call(t, http.MethodPost, path, dsse.BundleMediaType, read)
	if got.status != http.StatusOK || !strings.Contains(got.body, "run-1") ||
		!strings.Contains(got.body, "fetch-refund") || got.header.Get(digestHeader) != r.first.Digest {
		t.Fatalf("a signed read answered %+v", got)
	}
	r.call(t, http.MethodPost, path, dsse.BundleMediaType, read).is(t, http.StatusConflict, chain.CodeRunLogReplay,
		"a replayed read")
	r.call(t, http.MethodPost, path, "application/json", payload).is(t, http.StatusForbidden,
		chain.CodeRunLogUnsigned, "an unsigned read")
	if audit := r.audited(t); !strings.Contains(audit, "run-log-read") || !strings.Contains(audit, r.one.id) {
		t.Fatalf("the read was not audited with its signer: %s", audit)
	}
	newRoadRig(t).call(t, http.MethodPost, path, dsse.BundleMediaType, read).is(t, http.StatusNotFound, "",
		"a connector with no run log folder")
}

// is fails the test when a reply is not the status and code wanted.
func (got reply) is(t *testing.T, status int, code, what string) {
	t.Helper()
	if got.status != status || got.code != code {
		t.Fatalf("%s answered %+v, want %d %q", what, got, status, code)
	}
}

// newRoadRigWith is newRoadRig with extra settings and, when given, the state the connector starts from.
func newRoadRigWith(t *testing.T, extra map[string]string, held *egret.Held) *roadRig {
	t.Helper()
	one, two := newSigningKey(t), newSigningKey(t)
	first := signed(t, policyWith(1, "", one, two), one)
	store := &egret.MemoryStore{}
	key, err := egret.MarshalKey(newSigningKey(t).private)
	state := egret.State{ServerKey: key}
	if held != nil {
		state.Held = *held
	}
	if err != nil || store.Save(state) != nil {
		t.Fatalf("the server key was not kept: %v", err)
	}
	settings := map[string]string{
		originSetting: serverOrigin, egretOriginSetting: egretOrigin,
		feedSetting:   filepath.Join(t.TempDir(), "policy-feed.json"),
		countsSetting: filepath.Join(t.TempDir(), "counts.json"),
	}
	maps.Copy(settings, extra)
	c := wireChainWith(t, first, settings, store)
	if err := c.parts.FirstPolicy(t.Context()); err != nil {
		t.Fatalf("the first policy was not installed: %v", err)
	}
	return &roadRig{
		wiredChain: c, first: first, one: one, two: two, feed: settings[feedSetting],
		server: egret.ServerID(state), store: store,
	}
}
