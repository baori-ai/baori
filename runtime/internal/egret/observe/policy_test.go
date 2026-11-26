package observe

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
)

const (
	environment = "production"
	canaryEmail = "canary.person@example.invalid"
	canaryPhone = "+31600000000"
	canarySig   = "CANARYSIGNATURE0123456789"
)

type idleExecutor struct{ ran int }

func (e *idleExecutor) Apply(egret.DesiredState) []egret.Report {
	e.ran++
	return nil
}

type policyDoc struct {
	egret.DesiredState
	TrustPolicy map[string]any `json:"trust_policy"`
}

func policyEnvelopeFor(t *testing.T, key *ecdsa.PrivateKey, now time.Time) (string, string) {
	t.Helper()
	signer, err := dsse.NewSigner("egret-1", dsse.SchemeECDSAP256SHA256, key)
	if err != nil {
		t.Fatal(err)
	}
	payload := base64.StdEncoding.EncodeToString([]byte(`{"reach":["` + canaryEmail + `","` + canaryPhone + `"]}`))
	document := policyDoc{
		DesiredState: egret.DesiredState{
			Environment: environment, Freshness: egret.NewFreshness(now.Add(-time.Minute), 30*time.Minute, 4),
			ContractVersion: egret.ContractVersion,
		},
		TrustPolicy: map[string]any{
			"digest": "sha256:" + strings.Repeat("a", 64), "sequence": 3,
			"envelope": map[string]any{"payload": payload, "signatures": []map[string]string{{"sig": canarySig}}},
		},
	}
	envelope, err := egret.SignDocument(signer, dsse.PayloadTypeC9DesiredState, document)
	if err != nil {
		t.Fatal(err)
	}
	return string(envelope), payload
}

func assertHoldsNone(t *testing.T, payload string, texts ...string) {
	t.Helper()
	for _, text := range texts {
		for _, secret := range []string{canaryEmail, canaryPhone, canarySig, payload, "reach"} {
			if strings.Contains(text, secret) {
				t.Fatalf("%q holds %q", text, secret)
			}
		}
	}
}

// @obligation AC-9
// @obligation AC-10
// AC-9 and AC-10: a signed document that still carries a trust policy envelope, sent as the Egret statement, is
// refused with a named code, applies nothing and raises one refusal count by one, and the log line, the last
// refusal and the observed state hold the code and never the canary email, number, envelope payload or signature.
func TestPolicyEnvelopeRefusalIsCountedAndLeaksNothing(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(10_000, 0)
	envelope, payload := policyEnvelopeFor(t, key, now)
	var log bytes.Buffer
	refusals := NewRefusals(clock{now: now}, &log, sequence())
	store := &egret.MemoryStore{}
	_ = store.Save(egret.State{Trust: egret.Confirmed})
	executor := &idleExecutor{}
	pipeline := &apply.Pipeline{
		Pinned: egret.NewPinned(key.Public(), map[string]crypto.PublicKey{"egret-1": key.Public()}),
		Store:  store, Executor: executor, Clock: clock{now: now}, Record: refusals, Environment: environment,
	}
	outcomes := pipeline.Apply(context.Background(), egret.Reply{Statement: envelope})
	if len(outcomes) != 1 || outcomes[0].Code == "" || outcomes[0].Code == apply.CodeApplied || executor.ran != 0 {
		t.Fatalf("got %+v with %d runs, want a refusal and nothing applied", outcomes, executor.ran)
	}
	code := outcomes[0].Code
	observer := &Observer{Guard: fixedGuard{}, Refusals: refusals}
	state := observer.Observe(context.Background(), egret.ObservedState{Health: egret.HealthOK}, now)
	counted := state.Refusals.Document + state.Refusals.Signature + state.Refusals.Replay + state.Refusals.Action
	if counted != 1 || state.LastRefusal == nil || state.LastRefusal.Code != code {
		t.Fatalf("got %+v and %+v, want one refusal with the outcome's code", state.Refusals, state.LastRefusal)
	}
	reported, _ := json.Marshal(state)
	assertHoldsNone(t, payload, log.String(), string(reported))
	if !strings.Contains(log.String(), "code="+code) {
		t.Fatalf("the log did not carry the code: %s", log.String())
	}
}
