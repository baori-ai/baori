package apply

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	road "github.com/baori-ai/baori/runtime/internal/egret/seams"
)

const (
	kid    = "egret-statement-1"
	env    = "staging"
	digest = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
)

// applied is the outcome of a statement recorded.
var applied = []string{"statement:" + CodeApplied} //nolint:gochecknoglobals // a fixed expected outcome

type clock struct{ now time.Time }

func (c *clock) Now() time.Time                           { return c.now }
func (*clock) Sleep(context.Context, time.Duration) error { return nil }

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
	clock    *clock
	store    *countingStore
	exec     *executor
	record   *recorder
	c9       *C9Refused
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
	f := &fixture{
		t: t, doc: newKey(t), clock: &clock{now: time.Unix(1_800_000_000, 0)}, exec: &executor{},
		record: &recorder{}, c9: &C9Refused{},
	}
	f.store = &countingStore{}
	_ = f.store.MemoryStore.Save(egret.State{Trust: egret.Confirmed})
	pinned := egret.NewPinned(newKey(t).Public(), map[string]crypto.PublicKey{kid: f.doc.Public()})
	f.pipeline = &Pipeline{
		Pinned: pinned, Store: f.store, Executor: f.exec, Clock: f.clock, Record: f.record, Environment: env,
		C9: f.c9,
	}
	return f
}

// fresh is the freshness of a document issued a minute before the fixture's clock, living thirty minutes.
func (f *fixture) fresh(seq int64) egret.Freshness {
	return egret.NewFreshness(f.clock.now.Add(-time.Minute), 30*time.Minute, seq)
}

func (f *fixture) signAs(key *ecdsa.PrivateKey, id string, pt dsse.PayloadType, claims any) string {
	f.t.Helper()
	signer, err := dsse.NewSigner(id, dsse.SchemeECDSAP256SHA256, key)
	if err != nil {
		f.t.Fatal(err)
	}
	envelope, err := egret.SignDocument(signer, pt, claims)
	if err != nil {
		f.t.Fatalf("signing: %v", err)
	}
	return string(envelope)
}

// statementDoc is an Egret statement at an audit checkpoint sequence with the given freshness.
func statementDoc(checkpoint int64, fresh egret.Freshness) egret.EgretStatement {
	return egret.EgretStatement{
		Audience:     egret.StatementAudience{Project: "01J0000000000000000000000A", Server: "server-1"},
		CompanyState: "active",
		AuditCheckpoint: egret.AuditCheckpoint{
			Sequence: checkpoint, Digest: digest, IssuedAt: fresh.IssuedAt,
		},
		Freshness: fresh, ContractVersion: egret.ContractVersion,
	}
}

func (f *fixture) statement(key *ecdsa.PrivateKey, id string, checkpoint int64) string {
	f.t.Helper()
	return f.signAs(key, id, dsse.PayloadTypeC9EgretStatement, statementDoc(checkpoint, f.fresh(checkpoint)))
}

func pemOf(t *testing.T, key *ecdsa.PrivateKey) string {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(key.Public())
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

// rotation rotates the statement key to next, signed by the key in force.
func (f *fixture) rotation(by *ecdsa.PrivateKey, byID string, next *ecdsa.PrivateKey, nextID string, seq int64,
	use string, keys int,
) string {
	f.t.Helper()
	entries := make([]egret.KeyEntry, keys)
	for i := range entries {
		entries[i] = egret.KeyEntry{KeyID: nextID, Scheme: string(dsse.SchemeECDSAP256SHA256), PublicKey: pemOf(f.t, next)}
	}
	doc := egret.KeyRotation{
		KeyUse: use, Keys: entries, Freshness: f.fresh(seq), ContractVersion: egret.ContractVersion,
	}
	return f.signAs(by, byID, dsse.PayloadTypeC9KeyRotation, doc)
}

func (f *fixture) apply(reply egret.Reply) []string {
	f.t.Helper()
	var codes []string
	for _, outcome := range f.pipeline.Apply(context.Background(), reply) {
		codes = append(codes, string(outcome.Stream)+":"+outcome.Code)
	}
	return codes
}

func (f *fixture) state() egret.State {
	f.t.Helper()
	state, err := f.store.Load()
	if err != nil {
		f.t.Fatal(err)
	}
	return state
}

// @obligation UE-14
// AC-18: an Egret statement is recorded and shown in observed state, and changes nothing that runs: no desired state
// is held, nothing is executed, and the statement log holds it.
func TestUE14AStatementIsRecordedAndChangesNothingThatRuns(t *testing.T) {
	f := newFixture(t)
	log := &road.FakeStatementLog{}
	f.pipeline.Statements = log
	if got := f.apply(egret.Reply{Statement: f.statement(f.doc, kid, 4)}); !slices.Equal(got, applied) {
		t.Fatalf("got %v, want the statement applied", got)
	}
	state := f.state()
	if len(f.exec.ran) != 0 || state.Held.DesiredToken != "" || state.Desired != (egret.Mark{}) {
		t.Fatalf("the statement changed what runs: ran %d, held %+v", len(f.exec.ran), state.Held)
	}
	recordedAndShown(t, f, log, state)
	old := []string{"statement:" + chain.CodeStatementOld}
	if got := f.apply(egret.Reply{Statement: f.statement(f.doc, kid, 4)}); !slices.Equal(got, old) {
		t.Fatalf("got %v for an equal checkpoint, want statement-old", got)
	}
}

// recordedAndShown proves checkpoint 4 is in the statement log and in the observed statement block.
func recordedAndShown(t *testing.T, f *fixture, log *road.FakeStatementLog, state egret.State) {
	t.Helper()
	latest, ok, _ := log.Latest(context.Background())
	if !ok || latest.Sequence != 4 || latest.CompanyState != "active" {
		t.Fatalf("got log %+v, want checkpoint 4 recorded", latest)
	}
	observed := f.pipeline.Observed()
	want := egret.ObservedStatement{Sequence: 4, Digest: state.Statement.Digest, AppliedAt: f.clock.now.Unix()}
	if observed == nil || *observed != want {
		t.Fatalf("got observed %+v, want %+v", observed, want)
	}
}

// @obligation UE-14
// AC-18: an older checkpoint is statement-old, an expired statement statement-expired, the same statement again is
// unchanged, and each refusal is counted once in c9_refused.statements.
func TestUE14AnOlderOrExpiredStatementIsRefusedAndCountedOnce(t *testing.T) {
	f := newFixture(t)
	newest := f.statement(f.doc, kid, 9)
	if got := f.apply(egret.Reply{Statement: newest}); !slices.Equal(got, applied) {
		t.Fatalf("got %v, want applied", got)
	}
	if got := f.apply(egret.Reply{Statement: newest}); !slices.Equal(got, []string{"statement:unchanged"}) {
		t.Fatalf("got %v for the same statement, want unchanged", got)
	}
	older := f.statement(f.doc, kid, 3)
	for range 2 {
		f.apply(egret.Reply{Statement: older})
	}
	expired := f.signAs(f.doc, kid, dsse.PayloadTypeC9EgretStatement,
		statementDoc(12, egret.NewFreshness(f.clock.now.Add(-2*time.Hour), 30*time.Minute, 12)))
	wantExpired := []string{"statement:" + chain.CodeStatementExpired}
	if got := f.apply(egret.Reply{Statement: expired}); !slices.Equal(got, wantExpired) {
		t.Fatalf("got %v, want statement-expired", got)
	}
	if got := f.apply(egret.Reply{Statement: older}); !slices.Equal(got, []string{"statement:" + CodeSeen}) {
		t.Fatalf("got %v, want the older statement not counted again", got)
	}
	if block := f.c9.Block(); block == nil || block.Statements != 2 || block.KeyRotations != 0 {
		t.Fatalf("got %+v, want two statements counted", block)
	}
	if f.state().Statement.Sequence != 9 {
		t.Fatal("a refused statement replaced the recorded one")
	}
}

// @obligation UE-14
// AC-18: a statement under another key is refused with the dsse code, and a statement log that says the statement is
// old refuses it with statement-old; a log that fails is tried again on the next sync.
func TestUE14AStatementUnderAnotherKeyOrOldInTheLogIsRefused(t *testing.T) {
	f := newFixture(t)
	if got := f.apply(egret.Reply{Statement: f.statement(newKey(t), kid, 2)}); !slices.Equal(got,
		[]string{"statement:" + string(dsse.CodeChangedBytes)}) {
		t.Fatalf("got %v, want changed-bytes", got)
	}
	log := &road.FakeStatementLog{}
	_ = log.Record(context.Background(), road.Statement{Sequence: 50})
	f.pipeline.Statements = log
	if got := f.apply(egret.Reply{Statement: f.statement(f.doc, kid, 6)}); !slices.Equal(got,
		[]string{"statement:" + chain.CodeStatementOld}) {
		t.Fatalf("got %v, want statement-old from the log", got)
	}
	f.pipeline.Statements = failingLog{}
	retry := []string{"statement:" + CodeRetry}
	if got := f.apply(egret.Reply{Statement: f.statement(f.doc, kid, 7)}); !slices.Equal(got, retry) {
		t.Fatalf("got %v, want a retry", got)
	}
}

type failingLog struct{}

func (failingLog) Record(context.Context, road.Statement) error { return errors.New("disk full") }

func (failingLog) Latest(context.Context) (road.Statement, bool, error) {
	return road.Statement{}, false, nil
}

// @obligation UE-14
// AC-18: a key_rotation of any key but the statement key, or of two keys, is refused with statement-key-only and
// counted in c9_refused.key_rotations; a rotation applied before is unchanged when Egret sends it again.
func TestUE14AKeyRotationForAnotherKeyIsRefused(t *testing.T) {
	f := newFixture(t)
	next := newKey(t)
	for _, c := range []struct {
		use  string
		keys int
	}{{"egret-document", 1}, {"egret-statement", 2}} {
		got := f.apply(egret.Reply{KeyRotation: f.rotation(f.doc, kid, next, "egret-statement-2", 1, c.use, c.keys)})
		if !slices.Equal(got, []string{"key_rotation:" + chain.CodeStatementKeyOnly}) {
			t.Fatalf("%s x%d: got %v, want statement-key-only", c.use, c.keys, got)
		}
	}
	if block := f.c9.Block(); block == nil || block.KeyRotations != 2 {
		t.Fatalf("got %+v, want two rotations counted", block)
	}
	good := f.rotation(f.doc, kid, next, "egret-statement-2", 1, "egret-statement", 1)
	if got := f.apply(egret.Reply{KeyRotation: good}); !slices.Equal(got, []string{"key_rotation:applied"}) {
		t.Fatalf("got %v, want the statement key rotated", got)
	}
	if got := f.apply(egret.Reply{KeyRotation: good}); !slices.Equal(got, []string{"key_rotation:unchanged"}) {
		t.Fatalf("got %v for the same rotation again, want unchanged", got)
	}
}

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
	restarted := &Pipeline{Pinned: f.pipeline.Pinned, Store: f.store, Clock: f.clock, Environment: env}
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
