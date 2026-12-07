package apply

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

// @obligation UE-14
// AC-19: a rotation of the statement key while the server was offline is recovered at the next sync, before the
// statement signed by the new key is read; a statement issued before the rotation still verifies under the previous
// key, and one issued after it under the previous key is refused. The rotation survives a restart.
func TestUE14ALostRotationIsRecoveredAndOldStatementsStillVerify(t *testing.T) {
	f := newFixture(t)
	next := newKey(t)
	before := f.statement(f.doc, kid, 3)
	f.clock.now = f.clock.now.Add(10 * time.Minute)
	rotation := f.rotation(f.doc, kid, next, "egret-statement-2", 1, "egret-statement", 1)
	got := f.apply(egret.Reply{KeyRotation: rotation, Statement: f.statement(next, "egret-statement-2", 5)})
	if !slices.Equal(got, []string{"key_rotation:applied", "statement:applied"}) {
		t.Fatalf("got %v, want the rotation then the new statement applied", got)
	}
	restarted := &Pipeline{
		Pinned: f.pipeline.Pinned, Store: f.store, Clock: f.clock, Environment: env,
		Audience: f.pipeline.Audience,
	}
	_ = f.store.MemoryStore.Save(func() egret.State { s := f.state(); s.Statement = nil; return s }())
	outcomes := restarted.Apply(context.Background(), egret.Reply{Statement: before})
	if len(outcomes) != 1 || outcomes[0].Code != CodeApplied {
		t.Fatalf("got %+v, want a statement issued before the rotation still verified", outcomes)
	}
	after := f.statement(f.doc, kid, 8)
	outcomes = restarted.Apply(context.Background(), egret.Reply{Statement: after})
	if len(outcomes) != 1 || outcomes[0].Code == CodeApplied {
		t.Fatalf("got %+v, want a statement issued after the rotation under the old key refused", outcomes)
	}
}

// A pending connector, or one whose state does not read, applies nothing.
func TestAPendingConnectorAppliesNothing(t *testing.T) {
	f := newFixture(t)
	_ = f.store.MemoryStore.Save(egret.State{})
	if got := f.pipeline.Apply(context.Background(), egret.Reply{Statement: f.statement(f.doc, kid, 1)}); got != nil {
		t.Fatalf("got %v, want nothing applied", got)
	}
	f.store.fail = true
	f.pipeline.Run(context.Background(), egret.Reply{Statement: f.statement(f.doc, kid, 1)})
	if f.pipeline.Observed() != nil || f.store.saves != 0 {
		t.Fatal("a connector whose state does not read applied something")
	}
}

// signInDoc is an identity statement for one attempt with the given freshness.
func signInDoc(t *testing.T, attempt string, fresh egret.Freshness) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"iss": "egret", "aud": env, "sub": "person", "company": "company", "snapshot_version": "1",
		"auth_time": 1, "amr": []string{"webauthn"}, "attempt": attempt, "issued_at": fresh.IssuedAt,
		"expires_at": fresh.ExpiresAt, "nonce": fresh.Nonce, "sequence": fresh.Sequence, "contract_version": "1",
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// @obligation UE-04
// AC-60: a statement that is fresh but whose sign_in is past its own 5-minute expiry is refused for a console
// sign-in; a sign_in inside its window serves its attempt alone.
func TestAc60AnExpiredSignInInAFreshStatementIsRefused(t *testing.T) {
	f := newFixture(t)
	if _, err := f.pipeline.SignIn("attempt-1"); !errors.Is(err, egret.ErrShape) {
		t.Fatalf("got %v with no statement, want document-shape", err)
	}
	doc := statementDoc(2, f.fresh(2))
	doc.SignIn = signInDoc(t, "attempt-1", egret.NewFreshness(f.clock.now.Add(-30*time.Second), 5*time.Minute, 1))
	f.apply(egret.Reply{Statement: f.signAs(f.doc, kid, dsse.PayloadTypeC9EgretStatement, doc)})
	if identity, err := f.pipeline.SignIn("attempt-1"); err != nil || len(identity) == 0 {
		t.Fatalf("got %v, want the fresh sign-in", err)
	}
	if _, err := f.pipeline.SignIn("attempt-2"); err == nil || err.Error() != string(dsse.CodeIdentityMismatch) {
		t.Fatalf("got %v for another attempt, want identity-mismatch", err)
	}
	f.clock.now = f.clock.now.Add(6 * time.Minute)
	if _, err := f.pipeline.SignIn("attempt-1"); !errors.Is(err, egret.ErrWindow) {
		t.Fatalf("got %v, want the expired sign-in refused while the statement is fresh", err)
	}
	plain := statementDoc(3, f.fresh(3))
	f.apply(egret.Reply{Statement: f.signAs(f.doc, kid, dsse.PayloadTypeC9EgretStatement, plain)})
	if _, err := f.pipeline.SignIn("attempt-1"); !errors.Is(err, egret.ErrShape) {
		t.Fatalf("got %v for a statement with no sign_in, want document-shape", err)
	}
}

// @obligation UE-14
// AC-18: a sync reply refused for a removed field is counted in c9_refused.fields; any other refusal is not.
func TestUE14AReplyWithARemovedFieldIsCounted(t *testing.T) {
	c9 := &C9Refused{}
	if c9.Block() != nil {
		t.Fatal("an empty count is not nil")
	}
	c9.Reply(egret.ErrFieldRefused)
	c9.Reply(egret.ErrShape)
	if block := c9.Block(); block == nil || block.Fields != 1 {
		t.Fatalf("got %+v, want one field refusal", block)
	}
	var none *C9Refused
	none.Reply(egret.ErrFieldRefused)
	none.statement()
	none.keyRotation()
	if none.Block() != nil {
		t.Fatal("a nil count counted")
	}
}

func TestClassOfCodes(t *testing.T) {
	for code, want := range map[string]string{
		string(dsse.CodeWrongKey): ClassSignature, egret.ErrReplay.Code: ClassReplay, "document-shape": ClassDocument,
		"policy-unknown": ClassPolicy,
	} {
		if got := ClassOf(code); got != want {
			t.Errorf("%s: got %s, want %s", code, got, want)
		}
	}
	if class, code := classOf(errors.New("plain")); class != ClassDocument || code != egret.ErrShape.Code {
		t.Errorf("got %s %s for a plain error", class, code)
	}
	if PayloadOf("not json") != nil || PayloadOf(`{"payload":"%%"}`) != nil {
		t.Error("a broken envelope gave a payload")
	}
}
