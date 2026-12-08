package auditfeed_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/auditfeed"
	"github.com/baori-ai/baori/runtime/internal/egret/egretsettings"
)

const company = "01m89htrxp29v1q0swgp814fr5"

// ledger keeps events in memory the way egretsettings keeps them: all of a plan or none, unique on sequence.
type ledger struct {
	events  map[string][]egret.AuditEvent
	appends int
	err     error
}

func (l *ledger) Append(_ context.Context, company string, first, last int64, plan egretsettings.Plan) error {
	if l.err != nil {
		return l.err
	}
	held := l.events[company]
	head, stored := egretsettings.Head{}, map[int64]egretsettings.Stored{}
	for _, e := range held {
		head = egretsettings.Head{Sequence: e.Sequence, Hash: e.Hash}
		if e.Sequence >= first && e.Sequence <= last {
			stored[e.Sequence] = egretsettings.Stored{ULID: e.ULID, Hash: e.Hash}
		}
	}
	fresh, err := plan(head, stored)
	if err == nil {
		l.appends, l.events[company] = l.appends+1, append(held, fresh...)
	}
	return err
}

func newLedger() *ledger { return &ledger{events: map[string][]egret.AuditEvent{}} }

// chain builds events from..to of a company's chain after the given previous hash, each hashed as Egret hashes it.
func chain(from, to int64, previous string) []egret.AuditEvent {
	var out []egret.AuditEvent
	for seq := from; seq <= to; seq++ {
		e := egret.AuditEvent{
			ULID: fmt.Sprintf("01m9bd4zr4n0xexzv89d5y%04d", seq), Sequence: seq,
			RecordedAt: "2026-12-08T10:00:00.000000Z", Code: "agent.installed", ActorKind: "user",
			SubjectKind: "agent", SubjectID: "01m9bd4zr4n0xexzv89d5yhns8", PreviousHash: previous,
		}
		e.Hash = auditfeed.Hash(company, e)
		out, previous = append(out, e), e.Hash
	}
	return out
}

func batch(events []egret.AuditEvent) json.RawMessage {
	b := egret.AuditBatch{ContractVersion: egret.AuditBatchVersion, Answer: "events", Company: company, Events: events}
	raw, _ := json.Marshal(b)
	return raw
}

type signer struct {
	key   *ecdsa.PrivateKey
	calls int
}

func newSigner(_ *testing.T) *signer {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	return &signer{key: key}
}

func (s *signer) sign(payload []byte) ([]byte, error) {
	s.calls++
	sum := sha256.Sum256(payload)
	return ecdsa.SignASN1(rand.Reader, s.key, sum[:])
}

func (s *signer) verifies(c *egret.AuditConfirmation) bool {
	raw, err := base64.RawURLEncoding.DecodeString(c.Signature)
	sum := sha256.Sum256(auditfeed.ConfirmationBytes(*c))
	return err == nil && ecdsa.VerifyASN1(&s.key.PublicKey, sum[:], raw)
}

// @obligation AC-18
// TestAC18TheHashRecipeIsEgretsGoldenVector rebuilds Egret's ChainHasher golden vectors (egret@d33f3503
// tests/Unit/Audit/ChainHasherTest.php) byte for byte, and the published audit sample chains under it.
func TestAC18TheHashRecipeIsEgretsGoldenVector(t *testing.T) {
	golden := "01jcz5yq7m0000000000000000"
	actor, subject := "01jcz5yq7m0000000000000001", "01jcz5yq7m0000000000000002"
	e := egret.AuditEvent{
		Sequence: 1, RecordedAt: "2026-11-14T10:00:00.123456Z", Code: "roles.created", ActorKind: "person",
		ActorID: &actor, SubjectKind: "role", SubjectID: subject, Codes: []string{"members.invite", "audit.log.view"},
		PreviousHash: auditfeed.Genesis(strings.ToUpper(golden)),
	}
	want := `{"actor_id":"01jcz5yq7m0000000000000001","actor_kind":"person","code":"roles.created","codes":` +
		`["members.invite","audit.log.view"],"company":"01jcz5yq7m0000000000000000","object_id":null,` +
		`"object_kind":null,"previous_hash":"cf6259a5f2ffc562b2862faa66285d7141359222d019d881f726c4db170662de",` +
		`"reason":null,"recorded_at":"2026-11-14T10:00:00.123456Z","sequence":1,` +
		`"subject_id":"01jcz5yq7m0000000000000002","subject_kind":"role"}`
	if got := string(auditfeed.Canonical(golden, e)); got != want {
		t.Fatalf("canonical form\n got %s\nwant %s", got, want)
	}
	if got := auditfeed.Hash(golden, e); got != "97d2ab44fe69ec028930610562c650e374143b27977b7f8a31a605cb3a93fed4" {
		t.Fatalf("got hash %s", got)
	}
	reason := "line\n\"q\"\\\t\x01\b\f\r/é"
	e.Codes, e.Reason = []string{}, &reason
	if got := string(auditfeed.Canonical(golden, e)); !strings.Contains(got, `"codes":null`) ||
		!strings.Contains(got, `"line\n\"q\"\\\t\u0001\b\f\r/é"`) {
		t.Fatalf("empty codes or escapes differ from Egret's: %s", got)
	}
	raw, _ := os.ReadFile("../../../../packages/contract/conformance/samples/sync-reply-audit.json")
	var reply struct {
		Audit json.RawMessage `json:"audit"`
	}
	_ = json.Unmarshal(raw, &reply)
	feed := auditfeed.New(auditfeed.Options{Ledger: newLedger()})
	feed.Take(context.Background(), reply.Audit, newSigner(t).sign)
	if c := feed.Confirmation(); c == nil || c.LastSequence != 2 || c.Refused != "" {
		t.Fatalf("the published sample was not taken: %+v", c)
	}
}

func anyOf(checks ...bool) bool { return slices.Contains(checks, true) }

func recorder() (*[]string, func(string, ...any)) {
	said := &[]string{}
	return said, func(f string, a ...any) { *said = append(*said, fmt.Sprintf(f, a...)) }
}

// @obligation AC-18
// TestAC18AValidBatchIsStoredWholeAndConfirmedUntilALaterOneMovesPast stores a batch in one append and answers with
// the last sequence and hash signed by the server key, the same answer every report until the next batch.
func TestAC18AValidBatchIsStoredWholeAndConfirmedUntilALaterOneMovesPast(t *testing.T) {
	l, s := newLedger(), newSigner(t)
	feed := auditfeed.New(auditfeed.Options{Ledger: l, Company: strings.ToUpper(company)})
	first := chain(1, 3, auditfeed.Genesis(company))
	feed.Take(context.Background(), batch(first), s.sign)
	c := feed.Confirmation()
	if anyOf(l.appends != 1, len(l.events[company]) != 3, c.LastSequence != 3, c.LastHash != first[2].Hash,
		c.Company != company, c.ContractVersion != egret.AuditBatchVersion, !s.verifies(c), *feed.Confirmation() != *c) {
		t.Fatalf("got %d appends, %d events, confirmation %+v", l.appends, len(l.events[company]), c)
	}
	next := chain(4, 5, first[2].Hash)
	feed.Take(context.Background(), batch(next), s.sign)
	if moved := feed.Confirmation(); moved.LastSequence != 5 || moved.LastHash != next[1].Hash || !s.verifies(moved) {
		t.Fatalf("a later batch did not move the confirmation: %+v", moved)
	}
}

// @obligation AC-18
// TestAC18TheConfirmationSurvivesARestart keeps the signed answer on disk, so a new feed sends the same bytes.
func TestAC18TheConfirmationSurvivesARestart(t *testing.T) {
	keeper := auditfeed.File{Path: filepath.Join(t.TempDir(), "audit.json")}
	l, s := newLedger(), newSigner(t)
	before := auditfeed.New(auditfeed.Options{Ledger: l, Keeper: keeper})
	before.Take(context.Background(), batch(chain(1, 2, auditfeed.Genesis(company))), s.sign)
	after := auditfeed.New(auditfeed.Options{Ledger: l, Keeper: keeper})
	if got, want := after.Confirmation(), before.Confirmation(); got == nil || *got != *want {
		t.Fatalf("after a restart the confirmation is %+v, want %+v", got, want)
	}
	_ = os.WriteFile(keeper.Path, []byte("{"), 0o600)
	said, logf := recorder()
	broken := auditfeed.New(auditfeed.Options{Keeper: keeper, Logf: logf})
	if broken.Confirmation() != nil || len(*said) != 1 {
		t.Fatalf("an unreadable kept answer gave %+v and %v", broken.Confirmation(), said)
	}
	unkept := auditfeed.New(auditfeed.Options{
		Ledger: newLedger(), Logf: logf,
		Keeper: auditfeed.File{Path: filepath.Join(t.TempDir(), "missing", "audit.json")},
	})
	unkept.Take(context.Background(), batch(chain(1, 1, auditfeed.Genesis(company))), newSigner(t).sign)
	if unkept.Confirmation() == nil || len(*said) != 2 {
		t.Fatalf("a keeper that cannot write gave %+v and %v", unkept.Confirmation(), said)
	}
	other := auditfeed.New(auditfeed.Options{Ledger: newLedger()})
	other.Take(context.Background(), batch(chain(1, 1, auditfeed.Genesis(company))),
		func([]byte) ([]byte, error) { return nil, errors.New("the key is away") })
	if other.Confirmation() != nil {
		t.Fatalf("an unsigned confirmation was given")
	}
}

// @obligation AC-19
// TestAC19ARepeatedBatchStoresNothingAndResendsTheSameConfirmation stores a re-sent batch once and answers with the
// very same signed bytes, signing nothing new; a batch reaching past the head stores only the new events.
func TestAC19ARepeatedBatchStoresNothingAndResendsTheSameConfirmation(t *testing.T) {
	l, s := newLedger(), newSigner(t)
	feed := auditfeed.New(auditfeed.Options{Ledger: l})
	events := chain(1, 3, auditfeed.Genesis(company))
	feed.Take(context.Background(), batch(events), s.sign)
	first := feed.Confirmation()
	feed.Take(context.Background(), batch(events), s.sign)
	if len(l.events[company]) != 3 || s.calls != 1 || *feed.Confirmation() != *first {
		t.Fatalf("a repeat stored %d events, signed %d times, answered %+v", len(l.events[company]), s.calls,
			feed.Confirmation())
	}
	feed.Take(context.Background(), batch(append(events[1:], chain(4, 4, events[2].Hash)...)), s.sign)
	if len(l.events[company]) != 4 || feed.Confirmation().LastSequence != 4 {
		t.Fatalf("an overlapping batch stored %d events", len(l.events[company]))
	}
}

// @obligation AC-19
// TestAC19EachMismatchIsRefusedWithItsCodeAndStoresNothing refuses a wrong contract version or company, a gap, an
// overlap unlike what is stored, a broken link, a changed event and over 500 events, each with its code, storing none.
func TestAC19EachMismatchIsRefusedWithItsCodeAndStoresNothing(t *testing.T) {
	stored := chain(1, 2, auditfeed.Genesis(company))
	next := chain(3, 4, stored[1].Hash)
	edit := func(change func(b *egret.AuditBatch)) json.RawMessage {
		var b egret.AuditBatch
		_ = json.Unmarshal(batch(slices.Clone(next)), &b)
		change(&b)
		raw, _ := json.Marshal(b)
		return raw
	}
	cases := map[string]json.RawMessage{
		"audit-contract-version": edit(func(b *egret.AuditBatch) { b.ContractVersion = "egret.audit.batch.v2" }),
		"audit-company":          edit(func(b *egret.AuditBatch) { b.Company = "01m89htrxp29v1q0swgp814fr6" }),
		"audit-sequence-gap":     edit(func(b *egret.AuditBatch) { b.Events = chain(4, 4, stored[1].Hash) }),
		"audit-sequence-overlap": edit(func(b *egret.AuditBatch) {
			b.Events = append([]egret.AuditEvent{stored[1]}, next...)
			b.Events[0].ULID = "x"
		}),
		"audit-chain-broken":    edit(func(b *egret.AuditBatch) { b.Events[1].PreviousHash = stored[0].Hash }),
		"audit-hash-mismatch":   edit(func(b *egret.AuditBatch) { b.Events[1].Code = "agent.removed" }),
		"audit-batch-too-large": edit(func(b *egret.AuditBatch) { b.Events = make([]egret.AuditEvent, 501) }),
	}
	cases["audit-sequence-gap "] = edit(func(b *egret.AuditBatch) { b.Events[1].Sequence = 9 })
	for code, raw := range cases {
		l := newLedger()
		l.events[company] = slices.Clone(stored)
		feed := auditfeed.New(auditfeed.Options{Ledger: l, Company: company})
		feed.Take(context.Background(), raw, newSigner(t).sign)
		c := feed.Confirmation()
		if c == nil || anyOf(c.Refused != strings.TrimSpace(code), c.Signature != "", len(l.events[company]) != 2,
			l.appends != 0, c.Company == "") {
			t.Errorf("%s: answered %+v with %d stored", code, c, len(l.events[company]))
		}
	}
}

// @obligation AC-19
// TestAC19WhatCannotBeTakenChangesNothing leaves the answer alone for an unreadable or empty batch, a ledger error and
// a missing signer, takes nothing with no ledger, and refuses a nameless batch only when it knows its company.
func TestAC19WhatCannotBeTakenChangesNothing(t *testing.T) {
	said, logf := recorder()
	l := newLedger()
	feed := auditfeed.New(auditfeed.Options{Ledger: l, Logf: logf, SchemaVersion: 2})
	empty, _ := json.Marshal(egret.AuditBatch{ContractVersion: egret.AuditBatchVersion, Answer: "empty", Company: company})
	for _, raw := range []json.RawMessage{[]byte(`[`), empty, nil} {
		feed.Take(context.Background(), raw, newSigner(t).sign)
	}
	feed.Take(context.Background(), batch(chain(1, 1, auditfeed.Genesis(company))), nil)
	l.err = errors.New("the database is away")
	feed.Take(context.Background(), batch(chain(1, 1, auditfeed.Genesis(company))), newSigner(t).sign)
	if feed.Confirmation() != nil || len(*said) != 3 || feed.SettingsSchemaVersion() != 2 {
		t.Fatalf("got %+v after %v", feed.Confirmation(), said)
	}
	nameless, _ := json.Marshal(egret.AuditBatch{ContractVersion: egret.AuditBatchVersion, Company: "nobody"})
	feed.Take(context.Background(), nameless, nil)
	known := auditfeed.New(auditfeed.Options{Ledger: l, Company: company})
	known.Take(context.Background(), nameless, nil)
	if feed.Confirmation() != nil || known.Confirmation().Refused != "audit-company" {
		t.Fatalf("a nameless batch gave %+v and %+v", feed.Confirmation(), known.Confirmation())
	}
	var none *auditfeed.Feed
	none.Take(context.Background(), batch(nil), nil)
	none.Sleeping(time.Unix(5, 0))
	if anyOf(none.Confirmation() != nil, none.AsleepAt() != 0, none.SettingsSchemaVersion() != 0) {
		t.Fatalf("a nil feed answered")
	}
}

// @obligation AC-20
// TestAC20TheSleepNoticeIsReportedUntilCleared gives the time the connector goes to sleep, and none once cleared.
func TestAC20TheSleepNoticeIsReportedUntilCleared(t *testing.T) {
	feed := auditfeed.New(auditfeed.Options{})
	feed.Sleeping(time.Unix(1700, 0))
	at := feed.AsleepAt()
	feed.Sleeping(time.Time{})
	if at != 1700 || feed.AsleepAt() != 0 {
		t.Fatalf("asleep_at %d, then %d once cleared", at, feed.AsleepAt())
	}
}
