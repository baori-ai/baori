package apply

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/peers"
)

type failingSink struct{ fail bool }

func (s *failingSink) Save(string) error {
	if s.fail {
		return errors.New("disk full")
	}
	return nil
}

func (f *fixture) callsList(issued int64) string {
	f.t.Helper()
	return f.sign(f.doc, egret.CallsList{
		Issuer: "https://egret.test", Freshness: f.fresh(issued), ContractVersion: egret.ContractVersion,
		Entries: []json.RawMessage{json.RawMessage(
			`{"caller_environment":"caller","caller_key":{"kty":"EC"},"callee_environment":"` + env +
				`","entries":["refund"]}`,
		)},
	})
}

// @obligation AC-94
// TestCallsListIsVerifiedNeverOlderAndHandedToTheRuntime proves the signed who-may-call-whom list a sync reply
// carries is a DSSE envelope checked against the pinned document key, never older than the last handed over, and
// written as received where the runtime's calls between agents read it.
func TestCallsListIsVerifiedNeverOlderAndHandedToTheRuntime(t *testing.T) {
	f := newFixture(t)
	path := filepath.Join(t.TempDir(), "calls-list.jws")
	f.pipeline.Calls = peers.NewFileStore(path)
	first, older := f.callsList(9_000), f.callsList(8_000)
	f.steps([]step{
		{"a calls list", egret.Reply{Calls: first}, CodeApplied},
		{"the same list", egret.Reply{Calls: first}, CodeUnchanged},
		{"an older list", egret.Reply{Calls: older}, egret.ErrOlder.Code},
		{"a list signed by another key", egret.Reply{Calls: f.sign(newKey(t), egret.CallsList{
			Freshness: f.fresh(9_500),
		})}, string(dsse.CodeChangedBytes)},
		{
			"a list of another shape",
			egret.Reply{Calls: f.sign(f.doc, callsShape{"x": 1})},
			egret.ErrShape.Code,
		},
		{
			"a list of another contract",
			egret.Reply{Calls: f.sign(f.doc, egret.CallsList{Freshness: f.fresh(9_700)})},
			egret.ErrContractVersion.Code,
		},
	})
	if held, err := peers.NewFileStore(path).Load(); err != nil || held != first {
		t.Fatalf("the runtime holds %q, %v, want the verified list", held, err)
	}
	state, _ := f.store.Load()
	if state.Calls.Hash != hashOf(first) {
		t.Fatalf("the calls mark is %+v", state.Calls)
	}
	if state.Desired.Seq != 0 {
		t.Fatal("the calls list moved the desired state's mark")
	}
}

func TestCallsListHeldOffUndeliveredAndUnserved(t *testing.T) {
	f := newFixture(t)
	if code := f.apply(egret.Reply{Calls: f.callsList(9_000)}); code != CodeNoCalls {
		t.Fatalf("a connector serving no calls gave %s", code)
	}
	sink := &failingSink{fail: true}
	f.pipeline.Calls = sink
	if code := f.apply(egret.Reply{Calls: f.callsList(9_000)}); code != CodeUndelivered {
		t.Fatalf("a failed hand-over gave %s", code)
	}
	sink.fail = false
	if code := f.apply(egret.Reply{Calls: f.callsList(9_000)}); code != CodeApplied {
		t.Fatalf("the hand-over was not tried again: %s", code)
	}
	if code := f.apply(egret.Reply{Reconcile: true, Calls: f.callsList(9_100)}); code != CodeHeld {
		t.Fatalf("a list during a reconcile case gave %s", code)
	}
	if len(f.record.refusals) == 0 || f.record.refusals[0] != ClassAction+":"+CodeUndelivered {
		t.Fatalf("the failed hand-over was not recorded: %v", f.record.refusals)
	}
}
