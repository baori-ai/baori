package apply

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

// TestApplyRefusesBadDocuments proves a pending connector or an unreadable store applies nothing, and a document on
// another contract version, for another environment, with an extra field or outside its window is refused as a
// document.
func TestApplyRefusesBadDocuments(t *testing.T) {
	f := newFixture(t)
	f.steps(badDocumentSteps(f))
	if class, code := classOf(errors.New("other")); class != ClassDocument || code != egret.ErrShape.Code {
		t.Fatalf("an unnamed error was not a document refusal")
	}
	f.store.fail = true
	if f.pipeline.Apply(context.Background(), egret.Reply{Desired: "x"}) != nil || Current(f.store).Sequence != 0 {
		t.Fatalf("an unreadable store applied something")
	}
	pending := &Pipeline{Store: &egret.MemoryStore{}}
	pending.Run(context.Background(), egret.Reply{Desired: "x"})
	if PayloadOf("a.%%%.c") != nil || PayloadOf("") != nil {
		t.Fatalf("a broken token gave a payload")
	}
	for i := 0; i <= rememberRefused; i++ {
		f.pipeline.refuse(string(rune(i)), ClassDocument, "x")
	}
	if len(f.pipeline.refused) > rememberRefused {
		t.Fatalf("the refused memory grew past its bound")
	}
}

// @obligation AC-11
// @obligation AC-107
// TestAc11EngineFailureRetriesNextSync proves an engine that fails to run an action is a passing failure: the document
// is neither remembered as refused nor counted as an action refusal, and the next sync applies the same document.
func TestAc11EngineFailureRetriesNextSync(t *testing.T) {
	f := newFixture(t)
	good := f.desired(f.doc, f.now.Unix()-10, egret.ActionHealth)
	f.exec.code = egret.CodeActionRefused
	f.steps([]step{{"an engine failure", egret.Reply{Desired: good}, CodeRetry}})
	if len(f.record.refusals) != 0 || f.store.saves != 0 {
		t.Fatalf("an engine failure was counted or saved: %v saves %d", f.record.refusals, f.store.saves)
	}
	f.exec.code = ""
	f.steps([]step{{"the next sync", egret.Reply{Desired: good}, CodeApplied}})
	if len(f.exec.ran) != 2 || f.applied() == 0 {
		t.Fatalf("the next sync did not apply the document: ran %d", len(f.exec.ran))
	}
	for _, code := range lastingRefusals() {
		g := newFixture(t)
		g.exec.code = code
		doc := g.desired(g.doc, g.now.Unix()-10, egret.ActionHealth)
		g.steps([]step{{code, egret.Reply{Desired: doc}, code}, {code + " again", egret.Reply{Desired: doc}, CodeSeen}})
		if len(g.record.refusals) != 1 || g.record.refusals[0] != ClassAction+":"+code {
			t.Fatalf("%s was not counted once as an action refusal: %v", code, g.record.refusals)
		}
	}
}

// @obligation AC-48
// AC-48: an Egret stand-in still sending JWS documents is refused with jws-refused and the observed state counts it
// under Signature, the sentence telling the operator to update; a document whose nonce was accepted before is refused
// with document-replay and counted under Replay.
func TestJWSDocumentIsCountedUnderSignature(t *testing.T) {
	f := newFixture(t)
	jws := "eyJhbGciOiJFUzI1NiJ9.eyJjb250cmFjdF92ZXJzaW9uIjoiMSJ9.c2ln"
	f.steps([]step{{"a JWS desired state", egret.Reply{Desired: jws}, string(dsse.CodeJWSRefused)}})
	if strings.Join(f.record.refusals, ",") != ClassSignature+":"+string(dsse.CodeJWSRefused) {
		t.Fatalf("got %v, want the JWS counted under signature", f.record.refusals)
	}
	if ClassOf(string(dsse.CodeJWSRefused)) != ClassSignature {
		t.Fatal("jws-refused is not a signature refusal")
	}
	fresh := f.fresh(5)
	first := f.sign(f.doc, egret.DesiredState{Environment: env, Freshness: fresh, ContractVersion: egret.ContractVersion})
	fresh.Sequence = 6
	again := f.sign(f.doc, egret.DesiredState{Environment: env, Freshness: fresh, ContractVersion: egret.ContractVersion})
	f.steps([]step{
		{"a desired state", egret.Reply{Desired: first}, CodeApplied},
		{"its nonce again", egret.Reply{Desired: again}, egret.ErrReplay.Code},
	})
	if last := f.record.refusals[len(f.record.refusals)-1]; last != ClassReplay+":"+egret.ErrReplay.Code {
		t.Fatalf("got %s, want the replay counted under replay", last)
	}
}

// badDocumentSteps are documents refused for their shape, window, contract version, environment or payload type.
func badDocumentSteps(f *fixture) []step {
	version := egret.ContractVersion
	stale := egret.NewFreshness(f.now.Add(-2*time.Hour), 30*time.Minute, 9)
	return []step{
		{"another contract version", f.desiredReply(egret.DesiredState{
			Environment: env, Freshness: f.fresh(1), ContractVersion: "2",
		}), egret.ErrContractVersion.Code},
		{"another environment", f.desiredReply(egret.DesiredState{
			Environment: "other", Freshness: f.fresh(2), ContractVersion: version,
		}), CodeEnvironment},
		{"an extra field", f.desiredReply(map[string]any{"shell": "rm"}), egret.ErrShape.Code},
		{"outside its window", f.desiredReply(egret.DesiredState{
			Environment: env, Freshness: stale, ContractVersion: version,
		}), egret.ErrWindow.Code},
		{"a snapshot of the wrong shape", egret.Reply{Snapshot: f.sign(f.doc, snapshotShape{
			"grants": 1,
		})}, egret.ErrShape.Code},
		{"a snapshot for another environment", egret.Reply{Snapshot: f.sign(f.doc, egret.PermissionSnapshot{
			Freshness: f.fresh(3), ContractVersion: version,
		})}, CodeEnvironment},
		{"a snapshot as a desired state", egret.Reply{Desired: f.sign(f.doc, egret.PermissionSnapshot{
			Environment: env, Freshness: f.fresh(4), ContractVersion: version,
		})}, string(dsse.CodeWrongPayloadType)},
	}
}
