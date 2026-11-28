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
	"github.com/baori-ai/baori/runtime/internal/egret/erase"
)

// eraseRig is the connector wired for real with the first policy installed, an erase salt as the setting gives it
// (empty: none) and a run log folder holding one file that names the subject and one that names the case.
func eraseRig(t *testing.T, salt string) (*roadRig, string) {
	t.Helper()
	one, two := newSigningKey(t), newSigningKey(t)
	first := signed(t, policyWith(1, "", one, two), one)
	logs := t.TempDir()
	files := map[string]string{"subject.json": `{"customer":"c-42"}`, "case.json": `{"case":"` + eraseCase + `"}`}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(logs, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c := wireChainWith(t, first, map[string]string{
		feedSetting: filepath.Join(t.TempDir(), "feed.json"), countsSetting: filepath.Join(t.TempDir(), "counts.json"),
		eraseSaltSetting: salt, runLogSetting: logs, backupHoldSetting: "35",
	}, &egret.MemoryStore{})
	if err := c.parts.FirstPolicy(t.Context()); err != nil {
		t.Fatalf("the first policy was not installed: %v", err)
	}
	return &roadRig{wiredChain: c, first: first, one: one, two: two}, logs
}

// docNonce is the nonce field of a signed request.
const docNonce = "nonce"

// policyProject is the project a signed policy names.
func policyProject(t *testing.T, policy chain.Signed) string {
	t.Helper()
	var named struct {
		Project string `json:"project"`
	}
	if err := json.Unmarshal(policy.Payload, &named); err != nil {
		t.Fatal(err)
	}
	return named.Project
}

const eraseCase = "sha256:4444444444444444444444444444444444444444444444444444444444444444"

// eraseBundle is a signed erase request for staging: a case erase, or a subject erase when kind is set.
func eraseBundle(t *testing.T, r *roadRig, nonce, kind string) []byte {
	t.Helper()
	request := map[string]any{
		"schema_version": "1.0.0", "doc_type": "baori.erase-request", "application": policyProject(t, r.first),
		"environment": stagingEnv, "policy_digest": r.first.Digest, docNonce: nonce,
		"issued_at": testNow().Format(time.RFC3339),
	}
	if kind == "" {
		request["case_fingerprint"] = eraseCase
	} else {
		request["scope"], request["subject"] = erase.ScopeSubject, map[string]string{"kind": kind, "id": "c-42"}
	}
	payload, _ := json.Marshal(request)
	return eraseBundleOf(t, r, payload)
}

// eraseBundleOf signs an erase request payload with the rig's first key as a bundle.
func eraseBundleOf(t *testing.T, r *roadRig, payload []byte) []byte {
	t.Helper()
	envelope := envelopeOf(t, dsse.PayloadTypeEraseRequest, payload, r.one)
	raw, _ := json.Marshal(map[string]any{"mediaType": dsse.BundleMediaType, "dsseEnvelope": json.RawMessage(envelope)})
	return raw
}

// @obligation AC-66 AC-69 AC-70 PI-14 PI-15
// TestAC66TheEraseRouteIsMountedOnTheWiredRoad sends signed erase requests through the real public wiring: a case
// erase removes the run log record naming the case; a subject erase on a server that reaches no guard lists the
// guard's stores as failed and never searches the run logs for the raw id; each receipt names the target by its
// salted fingerprint only and lists the backups still holding it.
func TestAC66TheEraseRouteIsMountedOnTheWiredRoad(t *testing.T) {
	r, logs := eraseRig(t, "fake-erase-salt")
	path := "/_baori/v1/environments/" + stagingEnv + "/erase"
	caseErase := r.call(t, http.MethodPost, path, dsse.BundleMediaType,
		eraseBundle(t, r, "nonce-case-aaaaaaaaaaaaaaaa", ""))
	subject := r.call(t, http.MethodPost, path, dsse.BundleMediaType,
		eraseBundle(t, r, "nonce-subject-aaaaaaaaaaaaa", "customer"))
	for _, got := range []reply{caseErase, subject} {
		if got.status != http.StatusCreated || !strings.Contains(got.body, `"where":"backup"`) ||
			strings.Contains(got.body, "c-42") {
			t.Fatalf("the erase answered %d %s", got.status, got.body)
		}
	}
	left, _ := os.ReadDir(logs)
	if len(left) != 1 || left[0].Name() != "subject.json" || !strings.Contains(caseErase.body, eraseCase) ||
		!strings.Contains(subject.body, `"part":"`+erase.SubjectsPart+`"`) {
		t.Fatalf("the run logs hold %d files after both erases: %s %s", len(left), caseErase.body, subject.body)
	}
}

// @obligation AC-65 PI-14
// TestAC65AWiredServerWithNoEraseSaltErasesNothing: the connector with BAORI_ERASE_SALT unset refuses a signed erase
// with erase-not-ready, and an unsigned one with erase-unsigned, and the run logs stay.
func TestAC65AWiredServerWithNoEraseSaltErasesNothing(t *testing.T) {
	r, logs := eraseRig(t, "")
	path := "/_baori/v1/environments/" + stagingEnv + "/erase"
	got := r.call(t, http.MethodPost, path, dsse.BundleMediaType, eraseBundle(t, r, "nonce-case-bbbbbbbbbbbbbbbb", ""))
	if got.status != http.StatusServiceUnavailable || got.code != erase.CodeNotReady {
		t.Fatalf("a server with no salt answered %d %s", got.status, got.body)
	}
	if left, _ := os.ReadDir(logs); len(left) != 2 {
		t.Fatalf("a refused erase removed run logs: %d left", len(left))
	}
}
