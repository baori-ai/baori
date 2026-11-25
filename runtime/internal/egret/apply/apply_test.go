package apply

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

const (
	kid = "egret-1"
	env = "production"
)

type clock struct{ now time.Time }

func (c clock) Now() time.Time                           { return c.now }
func (clock) Sleep(context.Context, time.Duration) error { return nil }

type recorder struct{ refusals []string }

func (r *recorder) Refused(class, code string) { r.refusals = append(r.refusals, class+":"+code) }

type executor struct {
	ran  []egret.DesiredState
	code string
}

func (e *executor) Apply(desired egret.DesiredState) []egret.Report {
	e.ran = append(e.ran, desired)
	code := e.code
	if code == "" {
		code = egret.CodeApplied
	}
	return []egret.Report{{Action: egret.ActionReport, Code: code}}
}

type countingStore struct {
	egret.MemoryStore
	saves int
	fail  bool
}

func (s *countingStore) Save(state egret.State) error {
	s.saves++
	return s.MemoryStore.Save(state)
}

func (s *countingStore) Load() (egret.State, error) {
	if s.fail {
		return egret.State{}, errors.New("unreadable")
	}
	return s.MemoryStore.Load()
}

type fixture struct {
	t        *testing.T
	doc      *ecdsa.PrivateKey
	now      time.Time
	store    *countingStore
	exec     *executor
	record   *recorder
	pipeline *Pipeline
}

func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("making a key: %v", err)
	}
	return key
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, doc: newKey(t), now: time.Unix(10_000, 0), exec: &executor{}, record: &recorder{}}
	f.store = &countingStore{}
	_ = f.store.MemoryStore.Save(egret.State{Trust: egret.Confirmed})
	pinned := egret.NewPinned(newKey(t).Public(), map[string]crypto.PublicKey{kid: f.doc.Public()})
	f.pipeline = &Pipeline{
		Pinned: pinned, Store: f.store, Executor: f.exec, Clock: clock{now: f.now}, Record: f.record, Environment: env,
	}
	return f
}

// fresh is the freshness of a document issued a minute before the fixture's clock, living thirty minutes, with a fresh
// nonce and the sequence given.
func (f *fixture) fresh(seq int64) egret.Freshness {
	return egret.NewFreshness(f.now.Add(-time.Minute), 30*time.Minute, seq)
}

func (f *fixture) desired(key *ecdsa.PrivateKey, seq int64, actions ...egret.Action) string {
	f.t.Helper()
	doc := egret.DesiredState{
		Environment: env, ConfigVersion: "c" + time.Unix(seq, 0).Format("150405"), Actions: actions,
		Freshness: f.fresh(seq), ContractVersion: egret.ContractVersion,
	}
	return f.sign(key, doc)
}

// sign signs a document as a DSSE envelope under the pinned key id, with the payload type of its Go type: a permission
// snapshot, a calls list, or a desired state for anything else.
func (f *fixture) sign(key *ecdsa.PrivateKey, claims any) string {
	f.t.Helper()
	pt := dsse.PayloadTypeC9DesiredState
	switch claims.(type) {
	case egret.PermissionSnapshot, snapshotShape:
		pt = dsse.PayloadTypeC9PermissionSnapshot
	case egret.CallsList, callsShape:
		pt = dsse.PayloadTypeC9CallsList
	}
	signer, err := dsse.NewSigner(kid, dsse.SchemeECDSAP256SHA256, key)
	if err != nil {
		f.t.Fatal(err)
	}
	envelope, err := egret.SignDocument(signer, pt, claims)
	if err != nil {
		f.t.Fatalf("signing: %v", err)
	}
	return string(envelope)
}

// snapshotShape and callsShape are payloads signed with the snapshot and calls-list types that their Go types refuse.
type (
	snapshotShape map[string]any
	callsShape    map[string]any
)

func (f *fixture) desiredReply(claims any) egret.Reply {
	f.t.Helper()
	return egret.Reply{Desired: f.sign(f.doc, claims)}
}

func (f *fixture) apply(reply egret.Reply) string {
	f.t.Helper()
	outcomes := f.pipeline.Apply(context.Background(), reply)
	if len(outcomes) == 0 {
		return ""
	}
	return outcomes[len(outcomes)-1].Code
}

// step is one reply the pipeline takes and the code its last document must reach.
type step struct {
	name  string
	reply egret.Reply
	want  string
}

func (f *fixture) steps(steps []step) {
	f.t.Helper()
	for _, s := range steps {
		if code := f.apply(s.reply); code != s.want {
			f.t.Fatalf("%s gave %s, want %s", s.name, code, s.want)
		}
	}
}

func (f *fixture) applied() egret.Seq {
	state, _ := f.store.Load()
	return state.Desired.Seq
}

// @obligation AC-10
// TestApplyNeverOlderBoundaries proves that with a last applied sequence n, a document at n and one older are refused
// as older, n+1 is applied, and n+2, which widens while a restore reconcile case is open, is applied
// only through the reconcile once the owner closes the case.
func TestApplyNeverOlderBoundaries(t *testing.T) {
	f := newFixture(t)
	n := f.now.Unix() - 100
	wider := f.desired(f.doc, n+2, egret.ActionWriteConfig)
	steps := []step{
		{"the first document", egret.Reply{Desired: f.desired(f.doc, n, egret.ActionHealth)}, CodeApplied},
		{"a document at n", egret.Reply{Desired: f.desired(f.doc, n, egret.ActionReport)}, egret.ErrOlder.Code},
		{"a document below n", egret.Reply{Desired: f.desired(f.doc, n-1, egret.ActionReport)}, egret.ErrOlder.Code},
		{"n+1", egret.Reply{Desired: f.desired(f.doc, n+1, egret.ActionHealth)}, CodeApplied},
		{"n+2 while the case is open", egret.Reply{Desired: wider, Reconcile: true}, CodeHeld},
	}
	f.steps(steps)
	if f.applied() != egret.Seq(n+1) {
		t.Fatalf("the held document moved State.Applied")
	}
	f.steps([]step{{"n+2 once the case closed", egret.Reply{Desired: wider}, CodeApplied}})
	if f.applied() != egret.Seq(n+2) {
		t.Fatalf("n+2 was not applied through the closed reconcile")
	}
	if strings.Join(f.record.refusals, ",") != "document:document-older,document:document-older" {
		t.Fatalf("the refusals were not recorded by class and code: %v", f.record.refusals)
	}
}

// @obligation AC-11
// TestApplyOrderAndPersistence proves the checks run in order, signature, then never-older, then the reconcile gate,
// then the executor, so a document failing an earlier check never reaches a later one; State.Applied advances and is
// saved only after a successful apply; and a restarted pipeline over the same store replays nothing.
func TestApplyOrderAndPersistence(t *testing.T) {
	f := newFixture(t)
	issued := f.now.Unix() - 10
	wrong := f.desired(newKey(t), issued+5, egret.ActionWriteConfig)
	good := f.desired(f.doc, issued, egret.ActionHealth)
	f.steps([]step{{"a wrongly signed document", egret.Reply{Desired: wrong}, string(dsse.CodeChangedBytes)}})
	f.exec.code = egret.CodeImageRefused
	f.steps([]step{
		{"a document the executor refuses", egret.Reply{Desired: good}, egret.CodeImageRefused},
		{"the same refused document", egret.Reply{Desired: good}, CodeSeen},
	})
	if len(f.exec.ran) != 1 || f.store.saves != 0 {
		t.Fatalf("a refused document advanced, saved or ran twice: ran %d saves %d", len(f.exec.ran), f.store.saves)
	}
	f.exec.code = ""
	next := f.desired(f.doc, issued+1, egret.ActionHealth)
	older := f.desired(f.doc, issued-1, egret.ActionHealth)
	f.steps([]step{
		{"a good document", egret.Reply{Desired: next}, CodeApplied},
		{"an older document", egret.Reply{Desired: older}, egret.ErrOlder.Code},
	})
	if f.store.saves != 1 || len(f.exec.ran) != 2 {
		t.Fatalf("the good apply was not saved once or the older reached the executor: saves %d", f.store.saves)
	}
	restarted := &Pipeline{Pinned: f.pipeline.Pinned, Store: f.store, Executor: f.exec, Clock: f.pipeline.Clock}
	if outcomes := restarted.Apply(context.Background(), egret.Reply{Desired: next}); outcomes[0].Code != CodeUnchanged {
		t.Fatalf("a restart replayed the applied document: %+v", outcomes)
	}
	if len(f.exec.ran) != 2 || Current(f.store).Sequence != issued+1 {
		t.Fatalf("a restart ran the executor again or lost the current document")
	}
}

// @obligation AC-13
// TestRestoreReconcileHoldsWidening proves that when a restored Egret asks for reconcile a case opens: a snapshot that
// removes grants re-applies by itself, one that adds grants waits, a desired state that only stops re-applies, one that
// starts waits, and nothing wider applies until the case closes.
func TestRestoreReconcileHoldsWidening(t *testing.T) {
	f := newFixture(t)
	base := f.now.Unix() - 50
	snapshot := func(issued int64, grants ...string) string {
		return f.sign(f.doc, egret.PermissionSnapshot{
			Environment: env, Version: "v", Grants: grants, Freshness: f.fresh(issued),
			ContractVersion: egret.ContractVersion,
		})
	}
	if code := f.apply(egret.Reply{Snapshot: snapshot(base, "read", "write")}); code != CodeApplied {
		t.Fatalf("the first snapshot was not applied: %s", code)
	}
	if code := f.apply(egret.Reply{Snapshot: snapshot(base+1, "read"), Reconcile: true}); code != CodeApplied {
		t.Fatalf("a removal did not re-apply by itself during reconcile: %s", code)
	}
	widened := snapshot(base+2, "read", "delete")
	if code := f.apply(egret.Reply{Snapshot: widened, Reconcile: true}); code != CodeHeld {
		t.Fatalf("a widening applied while the case was open: %s", code)
	}
	stop := f.desired(f.doc, base+3, egret.ActionStop, egret.ActionReport)
	if code := f.apply(egret.Reply{Desired: stop, Reconcile: true}); code != CodeApplied {
		t.Fatalf("a stopping desired state did not re-apply: %s", code)
	}
	start := f.desired(f.doc, base+4, egret.ActionStart)
	if code := f.apply(egret.Reply{Desired: start, Reconcile: true}); code != CodeHeld || len(f.exec.ran) != 1 {
		t.Fatalf("a starting desired state applied while the case was open: %s", code)
	}
	if state, _ := f.store.Load(); !state.Reconciling {
		t.Fatalf("the open case was not kept")
	}
	if code := f.apply(egret.Reply{Snapshot: widened, Desired: start}); code != CodeApplied {
		t.Fatalf("the held documents did not apply once the case closed: %s", code)
	}
}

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
