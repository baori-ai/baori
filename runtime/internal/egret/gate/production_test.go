package gate

import (
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// promote admits a staged release to production: staged by the test key, co-signed by b, approved by c.
func (w *world) promote(payload []byte, s statement) error {
	w.t.Helper()
	return w.admit(payload, imageA, w.approval(s, w.ring.c), w.ring.test, w.ring.b)
}

func digestOf(payload []byte) string {
	return chain.DigestOf(payload)
}

// @obligation AC-31
// TestProductionRefusalsAndTrain proves AC-31: an approval statement replayed with an equal sequence, one older than
// approval_expires_after_days by the connector's own clock and a production release with no co-signature are refused
// with approval-replayed, approval-expired and production-no-cosignature and counted under the approval class, and a
// train of three digests applies its releases in the listed order only.
func TestProductionRefusalsAndTrain(t *testing.T) {
	w := newWorld(t, Production, nil)
	for _, step := range trainSteps(w) {
		wantCode(t, step.name, step.err(), step.want)
		wantClass(t, step.name, step.want, chain.ClassApproval)
	}
	if got := w.ledger.load().Production; got.Sequence != 6 || got.Next != 1 {
		t.Fatalf("got the train %+v, want sequence 6 at its first release", got)
	}
}

type trainStep struct {
	name string
	err  func() error
	want string
}

func trainSteps(w *world) []trainStep {
	one, two, three := w.release(rel{sequence: 1}), w.release(rel{sequence: 2}), w.release(rel{sequence: 3})
	train := []string{digestOf(one), digestOf(two), digestOf(three)}
	promote := func(payload []byte, s statement) func() error { return func() error { return w.promote(payload, s) } }
	single := func(sequence int64, issued string) statement {
		return statement{sequence: sequence, issued: issued, releases: train[:1]}
	}
	alone := func(signer testKey) func() error {
		return func() error { return w.admit(one, imageA, w.approval(single(6, ""), w.ring.c), signer) }
	}
	first := statement{sequence: 5, releases: train}
	return []trainStep{
		{"the first release out of order", promote(two, first), CodeBinding},
		{"the train's first release", promote(one, first), admitted},
		{"the train's first release again", promote(one, first), admitted},
		{"skipping the second release", promote(three, first), CodeBinding},
		{"the train's second release", promote(two, first), admitted},
		{"the train's first release after the second", promote(one, first), CodeReplayed},
		{"the train's third release", promote(three, first), admitted},
		{"another statement at the same sequence", promote(one, single(5, earlier)), CodeReplayed},
		{"a lower sequence", promote(one, single(4, "")), CodeReplayed},
		{"a statement older than seven days", promote(one, single(6, "2026-08-25T09:59:59Z")), CodeExpired},
		{"a statement dated ahead of the clock", promote(one, single(6, "2026-09-01T10:05:01Z")), CodeExpired},
		{"no co-signature", alone(w.ring.test), CodeNoCosignature},
		{"the staging signer co-signing alone", alone(w.ring.a), CodeNoCosignature},
		{"a rollback exactly seven days old", promote(one, single(6, "2026-08-25T10:00:00Z")), admitted},
	}
}

func wantClass(t *testing.T, name, code, class string) {
	t.Helper()
	if code != admitted && apply.ClassOf(code) != class {
		t.Fatalf("%s: counted under %s, want %s", name, apply.ClassOf(code), class)
	}
}

// removeC appends a policy that drops c's key and adds another strict presence key for the same person.
func (w *world) removeC() {
	next := w.policy
	next.Sequence, next.Keys = 2, []contract.TrustPolicyKeysItem{
		w.ring.a.entry, w.ring.b.entry, w.ring.test.entry,
		newKey(w.t, "laptop-d", personC, true, chain.ScopeTest, chain.ScopeStrict).entry,
	}
	w.store.history = append(w.store.history, signedPolicy(w.t, next))
}

// @obligation AC-53
// TestStatementBinding proves AC-53: approval statements bound to another application, another environment and
// another policy digest, or naming another release, are refused with approval-binding, and statements signed by a key
// removed from the current policy, by a test key or not at all with approval-signer-outside; each is counted.
func TestStatementBinding(t *testing.T) {
	w := newWorld(t, Production, nil)
	w.removeC()
	payload := w.release(rel{})
	release := []string{digestOf(payload)}
	cases := map[string]struct {
		approval []byte
		want     string
	}{
		"another application": {w.approval(statement{
			sequence: 1, application: "P-01M8C0000000000000000000C0",
			releases: release,
		}, w.ring.a), CodeBinding},
		"another environment": {w.approval(statement{sequence: 1, environment: "production-eu", releases: release},
			w.ring.a), CodeBinding},
		"another policy digest": {w.approval(statement{
			sequence: 1, policy: w.store.history[0].Digest,
			releases: release,
		}, w.ring.a), CodeBinding},
		"another release": {w.approval(statement{sequence: 1, releases: []string{"sha256:" + sixtyFour("7c")}},
			w.ring.a), CodeBinding},
		"not a statement": {bundleOf(t, "application/vnd.baori.approval-statement.v1+json", []byte(`{"a":1}`),
			w.ring.a), CodeBinding},
		"a key removed from the policy": {
			w.approval(statement{sequence: 1, releases: release}, w.ring.c),
			CodeSignerOutside,
		},
		"a test key":   {w.approval(statement{sequence: 1, releases: release}, w.ring.test), CodeSignerOutside},
		"no statement": {nil, CodeSignerOutside},
	}
	for name, c := range cases {
		wantCode(t, name, w.admit(payload, imageA, c.approval, w.ring.test, w.ring.b), c.want)
		wantClass(t, name, c.want, chain.ClassApproval)
	}
}

// @obligation AC-31
// TestProductionNeedsPresenceKeysAndNoHold proves production refuses with production-presence-keys-short while the
// policy holds fewer strict presence keys than min_presence_keys, and with production-break-glass-hold inside the
// 72 hours after break glass, while staging never asks for the hold.
func TestProductionNeedsPresenceKeysAndNoHold(t *testing.T) {
	short := newWorld(t, Production, func(p *contract.TrustPolicy) { p.Production.MinPresenceKeys = 4 })
	payload := short.release(rel{})
	wantCode(t, "three presence keys of four", short.promote(payload, statement{
		sequence: 1,
		releases: []string{digestOf(payload)},
	}), CodePresenceKeysShort)
	held := newWorld(t, Production, nil)
	held.hold = chain.Refuse(CodeBreakGlassHold)
	wantCode(t, "inside the hold", held.promote(held.release(rel{}), statement{sequence: 1}), CodeBreakGlassHold)
	stagingHeld := newWorld(t, staging, nil)
	stagingHeld.hold = chain.Refuse(CodeBreakGlassHold)
	wantCode(t, "staging inside the hold", stagingHeld.admit(stagingHeld.release(rel{}), imageA, nil,
		stagingHeld.ring.a), admitted)
}

// @obligation AC-63
// TestApprovalAndRefusalAudit proves the gate audits an accepted approval statement with its key id, person and
// digest, and a refused approval and a refused release with their codes, and that no record holds key material.
func TestApprovalAndRefusalAudit(t *testing.T) {
	w := newWorld(t, Production, nil)
	w.now = w.now.Add(time.Minute)
	payload := w.release(rel{})
	wantCode(t, "approved", w.promote(payload, statement{sequence: 1, releases: []string{digestOf(payload)}}),
		admitted)
	wantCode(t, "replayed", w.promote(payload, statement{
		sequence: 1, issued: earlier,
		releases: []string{digestOf(payload)},
	}), CodeReplayed)
	want := []chain.AuditRecord{
		{Event: chain.EventApprovalAccepted, KeyID: string(w.ring.c.entry.KeyID), Person: personC},
		{Event: chain.EventApprovalRefused, Code: CodeReplayed},
		{Event: chain.EventReleaseRefused, Code: CodeReplayed, Digest: digestOf(payload)},
	}
	records := auditLines(t, w.audit)
	if len(records) != len(want) || records[0].Digest == "" {
		t.Fatalf("got %+v, want %+v", records, want)
	}
	for index, record := range records {
		record.At = time.Time{}
		if index == 0 {
			record.Digest = ""
		}
		if record != want[index] {
			t.Fatalf("record %d: got %+v, want %+v", index, record, want[index])
		}
	}
	if strings.Contains(w.audit.String(), w.ring.c.entry.PublicKey[:24]) {
		t.Fatal("an audit record holds key material")
	}
}
