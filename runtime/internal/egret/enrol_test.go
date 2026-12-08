package egret

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
)

// @obligation AC-1
// AC-1: a fresh connector makes an ECDSA P-256 key pair, sends the public key with the code, shows the two
// fingerprints, and applies no document until a person confirms them.
func TestAc1EnrolsAndGatesTrustOnBothFingerprints(t *testing.T) {
	documentKey := newKey(t)
	enrol, err := NewEnrolment("the-code", documentKey.Public())
	if err != nil {
		t.Fatalf("enrolling: %v", err)
	}
	request, err := enrol.Request()
	if err != nil || request.Code != "the-code" || request.PublicKey == "" {
		t.Fatalf("the enrol request is wrong: %+v %v", request, err)
	}
	server, document := enrol.Fingerprints()
	pending, err := enrol.Confirm(server, "wrong")
	if err == nil || pending.Trust == Confirmed {
		t.Fatalf("a wrong document fingerprint was confirmed")
	}
	if _, err := enrol.Confirm("wrong", document); err == nil {
		t.Fatalf("a wrong server fingerprint was confirmed")
	}
	state, err := enrol.Confirm(server, document)
	if err != nil || state.Trust != Confirmed {
		t.Fatalf("both fingerprints right did not confirm: %+v %v", state, err)
	}
}

// @obligation AC-1
// AC-1: before confirmation the connector is pending and applies no document.
func TestAc1PendingConnectorAppliesNoDocument(t *testing.T) {
	var pending State
	if pending.Accepts(DesiredStream, Seq(1)) {
		t.Fatalf("a pending connector accepted a desired-state document")
	}
	if pending.Accepts(SnapshotStream, Seq(1)) {
		t.Fatalf("a pending connector accepted a permission snapshot")
	}
}

func TestEnrolKeyIsP256(t *testing.T) {
	enrol, err := NewEnrolment("c", newKey(t).Public())
	if err != nil {
		t.Fatalf("enrolling: %v", err)
	}
	if enrol.Key().Algorithm() != cryptojob.AlgECDSAP256 {
		t.Fatalf("the server key was not P-256")
	}
}

// machineEnrolment is one install command run with an enrolment proof secret: what the fake Egret enrol received and
// the order the parts ran in.
type machineEnrolment struct {
	env      map[string]string
	secret   []byte
	requests []EnrolRequest
	ran      []string
}

func newMachineEnrolment(t *testing.T) *machineEnrolment {
	t.Helper()
	dir := t.TempDir()
	m := &machineEnrolment{secret: []byte("enrolment-proof-secret-made-by-egrets-client")}
	secretFile := filepath.Join(dir, "enrol-proof.key")
	if err := os.WriteFile(secretFile, m.secret, 0o600); err != nil {
		t.Fatalf("writing the secret: %v", err)
	}
	documentKey := newKey(t)
	documentFP, _ := Fingerprint(documentKey.Public())
	m.env = goodEnv(t, filepath.Join(dir, "state.json"))
	m.env["BAORI_EGRET_DOCUMENT_KEY"] = pkixBase64(t, documentKey.Public())
	m.env["BAORI_EXPECT_DOCUMENT_FINGERPRINT"] = "sha256:" + strings.ReplaceAll(documentFP, " ", "")
	m.env["BAORI_ENROL_PROOF_KEY_FILE"] = secretFile
	return m
}

func (m *machineEnrolment) build(t *testing.T) error {
	t.Helper()
	cfg, err := readConfig(envOf(m.env))
	if err != nil {
		t.Fatalf("reading the config: %v", err)
	}
	cfg.parts = Parts{
		FirstPolicy: func(context.Context) error { m.ran = append(m.ran, "first-policy"); return nil },
		Enrol: func(_ context.Context, _ *http.Client, request EnrolRequest) error {
			m.ran = append(m.ran, "enrol")
			m.requests = append(m.requests, request)
			return nil
		},
	}
	_, err = buildConnector(context.Background(), cfg, fixedClock{now: time.Unix(1000, 0)})
	return err
}

// TestEnrolmentCheckedByMachine proves an install command carrying the first policy, the document key fingerprint
// and an enrolment proof secret enrols with no fingerprint confirmation input: the document key is checked by
// machine, the first policy is installed before the enrol request leaves, and the request carries HMAC-SHA256 of the
// server public key under the secret. A wrong document key is refused by machine, installs nothing and sends nothing.
//
// @obligation AC-8
func TestEnrolmentCheckedByMachine(t *testing.T) {
	m := newMachineEnrolment(t)
	if err := m.build(t); err != nil {
		t.Fatalf("machine enrolment was refused: %v", err)
	}
	state, _ := NewFileStore(m.env[keyConnState]).Load()
	if state.Trust != Confirmed || !state.Enrolled {
		t.Fatalf("machine enrolment did not trust and enrol: %+v", state.Trust)
	}
	if !slices.Equal(m.ran, []string{"first-policy", "enrol"}) || len(m.requests) != 1 {
		t.Fatalf("the parts ran in the order %v", m.ran)
	}
	der, _ := base64.StdEncoding.DecodeString(m.requests[0].PublicKey)
	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write(der)
	_, _ = mac.Write([]byte("\n" + m.requests[0].Suite))
	if m.requests[0].Proof != base64.StdEncoding.EncodeToString(mac.Sum(nil)) {
		t.Fatalf("the enrol request does not carry the proof over the server public key")
	}
	wrong := newMachineEnrolment(t)
	other, _ := Fingerprint(newKey(t).Public())
	wrong.env["BAORI_EXPECT_DOCUMENT_FINGERPRINT"] = other
	if err := wrong.build(t); !errors.Is(err, ErrFingerprintMismatch) {
		t.Fatalf("a wrong document key was not refused by machine: %v", err)
	}
	if len(wrong.ran) != 0 {
		t.Fatalf("a wrong document key still ran %v", wrong.ran)
	}
	if pending, _ := NewFileStore(wrong.env[keyConnState]).Load(); pending.Trust == Confirmed {
		t.Fatalf("a wrong document key granted trust")
	}
}

// TestMachineEnrolmentEdges proves no expected document fingerprint is refused, a restart of an enrolled connector
// installs and sends nothing again, and a refused first policy stops the enrol request.
func TestMachineEnrolmentEdges(t *testing.T) {
	missing := newMachineEnrolment(t)
	delete(missing.env, "BAORI_EXPECT_DOCUMENT_FINGERPRINT")
	if err := missing.build(t); !errors.Is(err, ErrFingerprintMismatch) {
		t.Fatalf("no expected document fingerprint was not refused: %v", err)
	}
	m := newMachineEnrolment(t)
	for range 2 {
		if err := m.build(t); err != nil {
			t.Fatalf("machine enrolment was refused: %v", err)
		}
	}
	if len(m.requests) != 1 {
		t.Fatalf("a restart enrolled again: %d requests", len(m.requests))
	}
	refused := newMachineEnrolment(t)
	cfg, _ := readConfig(envOf(refused.env))
	cfg.parts.FirstPolicy = func(context.Context) error { return Refusal{Code: "policy-signer-outside"} }
	cfg.parts.Enrol = func(context.Context, *http.Client, EnrolRequest) error { t.Fatal("enrol ran"); return nil }
	if _, err := buildConnector(context.Background(), cfg, fixedClock{now: time.Unix(1000, 0)}); err == nil {
		t.Fatalf("a refused first policy did not stop enrolment")
	}
}
