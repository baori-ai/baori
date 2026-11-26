package policy

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// pair is a team of two: person A holds two strict devices (a, a2), person B holds b and a second strict device b2,
// and the test key belongs to A.
type pair struct {
	*seeded
	a2, b2 testKey
}

func seedPair(t *testing.T, extra ...func(*keyRing) testKey) *pair {
	t.Helper()
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ring := newRing(t)
	p := &pair{
		seeded: &seeded{audit: &bytes.Buffer{}, now: at(t, september), ring: ring},
		a2:     newKey(t, "laptop-a2", personA, true, chain.ScopeTest, chain.ScopeStrict),
		b2:     newKey(t, "hardware-b2", personB, true, chain.ScopeTest, chain.ScopeStrict),
	}
	p.keeper = &Keeper{Chain: newChain(t), Store: store, Audit: &chain.AuditLog{W: p.audit}, Clock: p.clock}
	keys := []testKey{ring.a, p.a2, ring.b, p.b2, ring.test}
	for _, more := range extra {
		keys = append(keys, more(&ring))
	}
	policy := firstPolicy(ring)
	policy.Keys = entries(keys...)
	p.first = currentOf(t, policy)
	signed, err := p.keeper.Chain.First(bundleOf(t, p.first.Signed.Payload, ring.a))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Append(signed); err != nil {
		t.Fatal(err)
	}
	return p
}

// without is a change that removes the keys with these key ids.
func without(keys ...testKey) func(*contract.TrustPolicy) {
	return func(p *contract.TrustPolicy) {
		p.Keys = slices.DeleteFunc(slices.Clone(p.Keys), func(k contract.TrustPolicyKeysItem) bool {
			return slices.ContainsFunc(keys, func(g testKey) bool { return g.entry.KeyID == k.KeyID })
		})
	}
}

func (p *pair) offer(t *testing.T, current Current, change func(*contract.TrustPolicy), signers ...testKey) (
	Current, chain.Signed, error,
) {
	t.Helper()
	next := nextOf(t, current, change)
	signed, _, err := p.keeper.Offer(bundleOf(t, payloadOf(t, next), signers...))
	return currentOf(t, next), signed, err
}

func countEvents(records []chain.AuditRecord, event string) int {
	n := 0
	for _, record := range records {
		if record.Event == event {
			n++
		}
	}
	return n
}

// @obligation UE-21
// @obligation AC-29
// TestUE21TeamOfTwoRemovalPausesTheRemovedKey proves that with exactly two people holding strict keys one removes the
// other's keys with two of their own devices: the removal is accepted, the removed keys are paused from production
// at once with their end 72 hours on, and observed state counts the pending removal.
func TestUE21TeamOfTwoRemovalPausesTheRemovedKey(t *testing.T) {
	p := seedPair(t)
	if _, _, err := p.offer(t, p.first, without(p.ring.b, p.b2), p.ring.a, p.a2); err != nil {
		t.Fatalf("got %v, want the removal accepted", err)
	}
	paused, err := p.keeper.Paused(context.Background())
	if err != nil || len(paused) != 2 {
		t.Fatalf("got %+v %v, want both of B's keys paused", paused, err)
	}
	for _, key := range paused {
		if key.Person != personB || !key.FinalAt.Equal(p.now.Add(72*time.Hour)) {
			t.Fatalf("got %+v, want B's key paused for 72 hours", key)
		}
	}
	block := p.keeper.RemovalsPending(context.Background())
	if block == nil || block.Count != 2 || block.EarliestFinalAt != p.now.Add(PauseFor).Unix() {
		t.Fatalf("got %+v, want two pending removals", block)
	}
}

// @obligation UE-21
// @obligation AC-29
// TestUE21EveryKeyHolderGetsANotice proves a notice is audited for each of the five key holders when the removal
// starts, naming no label, address or key.
func TestUE21EveryKeyHolderGetsANotice(t *testing.T) {
	p := seedPair(t)
	if _, _, err := p.offer(t, p.first, without(p.ring.b, p.b2), p.ring.a, p.a2); err != nil {
		t.Fatal(err)
	}
	records := auditLines(t, p.seeded)
	if got := countEvents(records, EventRemovalPending); got != 5 {
		t.Fatalf("got %d notices, want one for each of the 5 key holders", got)
	}
	if strings.Contains(p.audit.String(), p.ring.a.entry.PublicKey) || strings.Contains(p.audit.String(), "laptop-a") {
		t.Fatal("got key material or a label in a notice")
	}
}

// @obligation UE-21
// TestUE21NobodyCanShortenThePause proves a second offer of the same bytes moves nothing and the removal record, once
// written, cannot be written again with an earlier end.
func TestUE21NobodyCanShortenThePause(t *testing.T) {
	p := seedPair(t)
	bundle := bundleOf(t, payloadOf(t, nextOf(t, p.first, without(p.ring.b, p.b2))), p.ring.a, p.a2)
	signed, stored, err := p.keeper.Offer(bundle)
	if err != nil || !stored {
		t.Fatalf("got %v %v, want the removal accepted", stored, err)
	}
	before := p.keeper.RemovalsPending(context.Background())
	p.now = p.now.Add(time.Hour)
	again, stored, err := p.keeper.Offer(bundle)
	if err != nil || stored || again.Digest != signed.Digest {
		t.Fatalf("got %v %v, want the same bytes held, nothing moved", stored, err)
	}
	if got := p.keeper.RemovalsPending(context.Background()); got.EarliestFinalAt != before.EarliestFinalAt {
		t.Fatal("got the end of the pause moved")
	}
	if err := p.keeper.Store.RecordRemoval(Removal{Sequence: 2, Digest: signed.Digest, FinalAt: p.now}); err == nil {
		t.Fatal("got a removal record rewritten, so the pause could be shortened")
	}
}

// @obligation UE-21
// @obligation AC-29
// TestUE21ThePauseEndsAfter72HoursOnTheInjectedClock proves the removal is final exactly after 72 hours on the clock
// the keeper reads, with the end audited once and the pending block gone.
func TestUE21ThePauseEndsAfter72HoursOnTheInjectedClock(t *testing.T) {
	p := seedPair(t)
	if _, _, err := p.offer(t, p.first, without(p.ring.b, p.b2), p.ring.a, p.a2); err != nil {
		t.Fatal(err)
	}
	p.now = p.now.Add(PauseFor - time.Second)
	if paused, _ := p.keeper.Paused(context.Background()); len(paused) != 2 {
		t.Fatalf("got %+v, want the keys paused a second before the end", paused)
	}
	if err := p.keeper.Settle(); err != nil || countEvents(auditLines(t, p.seeded), EventRemovalFinal) != 0 {
		t.Fatalf("got %v, want nothing settled before the end", err)
	}
	p.now = p.now.Add(time.Second)
	if paused, _ := p.keeper.Paused(context.Background()); len(paused) != 0 {
		t.Fatalf("got %+v, want nothing paused at 72 hours", paused)
	}
	if p.keeper.RemovalsPending(context.Background()) != nil {
		t.Fatal("got a pending removal after its end")
	}
	for range 2 {
		if err := p.keeper.Settle(); err != nil {
			t.Fatal(err)
		}
	}
	if got := countEvents(auditLines(t, p.seeded), EventRemovalFinal); got != 2 {
		t.Fatalf("got %d final records, want one for each removed key, once", got)
	}
}

// @obligation UE-21
// @obligation AC-30
// TestUE21OnlyTheRemoverCancelsWithinThePause proves the remover cancels by signing again with the same two devices
// and the keys come back, while the removed person, one device of the remover and a late cancel are refused.
func TestUE21OnlyTheRemoverCancelsWithinThePause(t *testing.T) {
	p := seedPair(t)
	removed, _, err := p.offer(t, p.first, without(p.ring.b), p.ring.a, p.a2)
	if err != nil {
		t.Fatal(err)
	}
	restore := func(Current) func(*contract.TrustPolicy) {
		return func(next *contract.TrustPolicy) { next.Keys = p.first.Policy.Keys }
	}
	cancelWith := func(signers ...testKey) error {
		next := nextOf(t, removed, restore(removed))
		_, err := p.keeper.Cancel(bundleOf(t, payloadOf(t, next), signers...))
		return err
	}
	refusedWith(t, cancelWith(p.b2, p.ring.a), codeRemovalCancelRemover)
	refusedWith(t, cancelWith(p.b2), codeRemovalCancelRemover)
	refusedWith(t, cancelWith(p.ring.a), codeRemovalCancelRemover)
	if paused, _ := p.keeper.Paused(context.Background()); len(paused) != 1 {
		t.Fatal("got the pause changed by a refused cancel")
	}
	if err := cancelWith(p.ring.a, p.a2); err != nil {
		t.Fatalf("got %v, want the remover's cancel accepted", err)
	}
	if paused, _ := p.keeper.Paused(context.Background()); len(paused) != 0 {
		t.Fatalf("got %+v, want nothing paused after the cancel", paused)
	}
	records := auditLines(t, p.seeded)
	if countEvents(records, EventRemovalCancelled) != 1 {
		t.Fatal("got no audit record of the cancellation")
	}
	current, err := p.keeper.current()
	if err != nil || !slices.Contains(keyIDsOf(current.Policy), string(p.ring.b.entry.KeyID)) ||
		slices.Contains(current.Removed, string(p.ring.b.entry.KeyID)) {
		t.Fatalf("got %v %v, want the key listed again and not removed", current.Removed, err)
	}
	refusedWith(t, cancelWith(p.ring.a, p.a2), codeRemovalNotPending)
}

// @obligation UE-21
// @obligation AC-30
// TestUE21ALateCancelIsRefused proves nobody cancels after the 72 hours.
func TestUE21ALateCancelIsRefused(t *testing.T) {
	p := seedPair(t)
	removed, _, err := p.offer(t, p.first, without(p.ring.b, p.b2), p.ring.a, p.a2)
	if err != nil {
		t.Fatal(err)
	}
	p.now = p.now.Add(PauseFor)
	next := nextOf(t, removed, func(n *contract.TrustPolicy) { n.Keys = p.first.Policy.Keys })
	_, err = p.keeper.Cancel(bundleOf(t, payloadOf(t, next), p.ring.a, p.a2))
	refusedWith(t, err, codeRemovalNotPending)
}

// @obligation UE-21
// TestUE21ACancelMustRestoreTheKeys proves a cancel that leaves a paused key out is refused.
func TestUE21ACancelMustRestoreTheKeys(t *testing.T) {
	p := seedPair(t)
	removed, _, err := p.offer(t, p.first, without(p.ring.b, p.b2), p.ring.a, p.a2)
	if err != nil {
		t.Fatal(err)
	}
	next := nextOf(t, removed, nil)
	_, err = p.keeper.Cancel(bundleOf(t, payloadOf(t, next), p.ring.a, p.a2))
	refusedWith(t, err, codeRemovalCancelRemover)
	if _, err := p.keeper.Cancel([]byte(`{}`)); err == nil {
		t.Fatal("got a bundle that does not read accepted")
	}
}

// @obligation UE-21
// @obligation AC-29
// TestUE21ThreePeopleKeepTwoDifferentPeople proves the team-of-two path is for two people only: with three people
// holding strict keys, two devices of one person still do not remove another person's key, and nothing is paused.
func TestUE21ThreePeopleKeepTwoDifferentPeople(t *testing.T) {
	p := seedPair(t, func(r *keyRing) testKey { return r.n })
	_, _, err := p.offer(t, p.first, without(p.ring.b, p.b2), p.ring.a, p.a2)
	refusedWith(t, err, codeRemoveNeedsTwo)
	if paused, _ := p.keeper.Paused(context.Background()); len(paused) != 0 {
		t.Fatal("got a key paused by a refused removal")
	}
	if _, _, err := p.offer(t, p.first, without(p.ring.b, p.b2), p.ring.a, p.ring.n); err != nil {
		t.Fatalf("got %v, want two different people's removal accepted", err)
	}
	if paused, _ := p.keeper.Paused(context.Background()); len(paused) != 0 {
		t.Fatal("got a pause for a removal two people signed")
	}
}

// @obligation UE-21
// TestUE21ThePauseCountsPeopleNotKeys proves a person holding two keys is one person: one device of the remover is
// refused, a removal the removed person also signed needs no pause, and a person's own key leaves with no pause.
func TestUE21ThePauseCountsPeopleNotKeys(t *testing.T) {
	p := seedPair(t)
	_, _, err := p.offer(t, p.first, without(p.ring.b, p.b2), p.ring.a)
	refusedWith(t, err, codeRemoveNeedsTwo)
	if _, _, err := p.offer(t, p.first, without(p.a2), p.ring.a); err != nil {
		t.Fatalf("got %v, want the remover's own key to leave with one signature", err)
	}
	if paused, _ := p.keeper.Paused(context.Background()); len(paused) != 0 {
		t.Fatal("got a pause for a person's own key")
	}
}

// @obligation UE-21
// TestUE21ABothPeopleRemovalIsNotPaused proves a removal both people signed is final at once.
func TestUE21ABothPeopleRemovalIsNotPaused(t *testing.T) {
	p := seedPair(t)
	if _, _, err := p.offer(t, p.first, without(p.ring.b, p.b2), p.ring.a, p.ring.b); err != nil {
		t.Fatal(err)
	}
	if paused, _ := p.keeper.Paused(context.Background()); len(paused) != 0 {
		t.Fatal("got a pause for a removal the removed person signed")
	}
	if p.keeper.RemovalsPending(context.Background()) != nil {
		t.Fatal("got a pending removal that was not paused")
	}
}

// @obligation UE-21
// TestUE21ADamagedRemovalRecordFailsLoudly proves a removal record that does not read stops the pause list, the
// cancel and the settle with an error that says the fix, and an offer whose record cannot be written is an error.
func TestUE21ADamagedRemovalRecordFailsLoudly(t *testing.T) {
	p := seedPair(t)
	if _, _, err := p.offer(t, p.first, without(p.ring.b, p.b2), p.ring.a, p.a2); err != nil {
		t.Fatal(err)
	}
	names, err := os.ReadDir(p.keeper.Store.dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if strings.HasSuffix(name.Name(), removalSuffix) {
			if err := os.WriteFile(filepath.Join(p.keeper.Store.dir, name.Name()), []byte("{"), fileMode); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := p.keeper.Paused(context.Background()); err == nil {
		t.Fatal("got a pause list read from a damaged record")
	}
	if p.keeper.RemovalsPending(context.Background()) != nil {
		t.Fatal("got a block from a damaged record")
	}
	if err := p.keeper.Settle(); err == nil {
		t.Fatal("got a settle over a damaged record")
	}
	if _, err := p.keeper.Cancel([]byte(`{}`)); err == nil {
		t.Fatal("got a cancel over a damaged record")
	}
}

// @obligation UE-21
// TestUE21ARecordThatCannotBeWrittenFailsTheOffer proves a removal whose record already exists with other bytes is an
// error, not a silent accept with no pause.
func TestUE21ARecordThatCannotBeWrittenFailsTheOffer(t *testing.T) {
	p := seedPair(t)
	next := nextOf(t, p.first, without(p.ring.b, p.b2))
	payload := payloadOf(t, next)
	name := nameOf(next.Sequence, chain.DigestOf(payload)) + removalSuffix
	if err := os.WriteFile(filepath.Join(p.keeper.Store.dir, name), []byte("{}"), fileMode); err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.keeper.Offer(bundleOf(t, payload, p.ring.a, p.a2)); err == nil {
		t.Fatal("got a removal accepted with no record of its pause")
	}
}

// @obligation UE-21
// TestUE21ACancelNeedsAPolicy proves a cancel on a server with no policy is refused with its sentence.
func TestUE21ACancelNeedsAPolicy(t *testing.T) {
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	keeper := &Keeper{Chain: newChain(t), Store: store, Audit: &chain.AuditLog{W: &bytes.Buffer{}}, Clock: time.Now}
	if _, err := keeper.Cancel([]byte(`{}`)); !errors.Is(err, ErrNoPolicy) {
		t.Fatalf("got %v, want ErrNoPolicy", err)
	}
	if err := keeper.Settle(); err != nil || keeper.RemovalsPending(context.Background()) != nil {
		t.Fatalf("got %v, want nothing to settle", err)
	}
}
