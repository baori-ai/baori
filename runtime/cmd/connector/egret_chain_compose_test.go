//go:build dockerproofs

package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// publicURL is the connector's public listener as the compose profile publishes it.
const publicURL = "http://127.0.0.1:8444"

// @obligation AC-39
// @obligation AC-71
// TestComposeChainTakesPoliciesStraightToTheServer runs last in this package. It enrols a fresh connector whose
// install carries the first trust policy, installed by machine, while the stand-in names the next policy: the desired
// state is refused with policy-unknown. A policy signed outside the policy is refused on the public route before it
// is stored; the next policy PUT straight to the server is taken, and the same desired state then passes the policy
// check at the next sync and reaches the release gate. Observed state carries the digest, sequence and counts and
// never the reach address.
func TestComposeChainTakesPoliciesStraightToTheServer(t *testing.T) {
	p := ready(t)
	one, two, outside := newSigningKey(t), newSigningKey(t), newSigningKey(t)
	first := signed(t, policyWith(1, "", one, two), one)
	next := signed(t, policyWith(2, first.Digest, one, two), one)
	p.freshChain(t, first, next)
	p.mode(t, "good")
	p.waitingOn(t, first)
	outsider := signed(t, policyWith(2, first.Digest, one, two), outside)
	if status := putPolicy(t, outsider); status != http.StatusForbidden {
		t.Fatalf("a policy signed outside the policy answered %d, want 403", status)
	}
	if status := putPolicy(t, next); status != http.StatusCreated {
		t.Fatalf("the next policy answered %d, want 201", status)
	}
	p.mode(t, "good")
	after := p.observed(t, func(o egret.ObservedState) bool {
		return o.TrustPolicy != nil && o.TrustPolicy.Sequence == 2 && o.Refusals.Release > 0
	})
	encoded, _ := json.Marshal(after)
	if bytes.Contains(encoded, []byte(canaryReach)) || after.TrustPolicy.Counts.ReachPeople != 1 {
		t.Fatalf("observed state carried a reach value or miscounted: %s", encoded)
	}
}

// waitingOn waits for the desired state naming the next policy to be refused with policy-unknown while first is held.
func (p *proof) waitingOn(t *testing.T, first chain.Signed) {
	t.Helper()
	waiting := p.observed(t, func(o egret.ObservedState) bool {
		return o.TrustPolicy != nil && o.Refusals.Policy > 0
	})
	if waiting.TrustPolicy.Digest != first.Digest || waiting.LastRefusal == nil ||
		waiting.LastRefusal.Code != chain.CodePolicyUnknown {
		t.Fatalf("the desired state naming the next policy was not refused with policy-unknown: %+v", waiting)
	}
}

// freshChain enrols a fresh connector on an empty state volume, its install carrying the first policy, with the
// stand-in naming the next policy in every desired state.
func (p *proof) freshChain(t *testing.T, first, next chain.Signed) {
	t.Helper()
	p.chainWith(t, first, next, nil)
}

// chainWith is freshChain with more files in the chain folder the stand-in and the connector read at /run/chain, and
// more compose settings laid over the proof's. It gives the chain folder.
func (p *proof) chainWith(t *testing.T, first, next chain.Signed, files map[string][]byte, extra ...string) string {
	t.Helper()
	dir := t.TempDir()
	all := map[string][]byte{"policy.json": first.Payload, "policy.sigstore.json": first.Bundle}
	maps.Copy(all, files)
	for name, data := range all {
		//nolint:gosec // the container user reads it
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatalf("writing %s: %v", name, err)
		}
	}
	if err := os.Chmod(dir, 0o755); err != nil { //nolint:gosec // the container user reads the folder
		t.Fatalf("opening the policy folder: %v", err)
	}
	p.env = slices.DeleteFunc(p.env, func(pair string) bool { return strings.HasPrefix(pair, "BAORI_EXPECT_") })
	p.env = append(p.env, "BAORI_TEST_CHAIN_DIR="+dir,
		"BAORI_TEST_TRUST_POLICY_FILE=/run/chain/policy.json",
		"BAORI_TEST_TRUST_POLICY_BUNDLE_FILE=/run/chain/policy.sigstore.json",
		"BAORI_TEST_STANDIN_POLICY_DIGEST="+next.Digest,
		"BAORI_TEST_STANDIN_POLICY_SEQUENCE="+strconv.FormatInt(sequenceOf(t, next), 10))
	p.env = append(p.env, extra...)
	_ = p.compose("rm", "-sf", "connector")
	_ = p.run("docker", "volume", "rm", "-f", project+"_connector-state")
	if err := p.compose("up", "-d", "--wait", "--force-recreate", "stand-in-egret"); err != nil {
		t.Fatalf("restarting the stand-in: %v", err)
	}
	if err := readable(p.secretDir, "enrol_code", p.freshCode(t)); err != nil {
		t.Fatalf("writing the code: %v", err)
	}
	if err := p.compose("up", "-d", "--wait", "connector"); err != nil {
		logs, _ := p.output("docker", "compose", "-p", project, "-f", "docker/compose.yaml", "logs", "connector")
		t.Fatalf("starting the connector: %v\n%s", err, logs)
	}
	if err := p.confirm(); err != nil {
		t.Fatalf("confirming the connector: %v", err)
	}
	return dir
}

// freshCode issues an enrolment code on the stand-in just recreated. The first connection to a port the engine has
// just published again may be dropped, so a transport failure is tried again within a bounded time.
func (p *proof) freshCode(t *testing.T) string {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		var issued map[string]string
		err := p.call(http.MethodPost, standInURL+"/stand-in/codes", nil, &issued)
		if err == nil {
			return issued["code"]
		}
		if time.Now().After(deadline) {
			t.Fatalf("issuing a code: %v", err)
		}
		select {
		case <-t.Context().Done():
			t.Fatalf("issuing a code: %v", t.Context().Err())
		case <-time.After(500 * time.Millisecond):
		}
	}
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

// putPolicy sends a policy bundle to the connector's public route from outside the containers.
func putPolicy(t *testing.T, policy chain.Signed) int {
	t.Helper()
	url := publicURL + "/_baori/v1/policies/" + policy.Digest
	request, _ := http.NewRequestWithContext(t.Context(), http.MethodPut, url, bytes.NewReader(policy.Bundle))
	request.Header.Set("Content-Type", "application/vnd.dev.sigstore.bundle.v0.3+json")
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("sending the policy: %v", err)
	}
	_ = answer.Body.Close()
	return answer.StatusCode
}
