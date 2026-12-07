package policy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

func folderBytes(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, entry := range entries {
		raw, err := os.ReadFile(filepath.Clean(filepath.Join(dir, entry.Name())))
		if err != nil {
			t.Fatal(err)
		}
		files[entry.Name()] = string(raw)
	}
	return files
}

// TestWriteOnce never rewrites an accepted policy: a second write of the same digest changes nothing and a write of
// other bytes under the same name is refused by O_EXCL.
//
// @obligation AC-52
func TestWriteOnce(t *testing.T) {
	s := seed(t)
	signed, ok, err := s.keeper.Store.Current()
	if err != nil || !ok {
		t.Fatal(err)
	}
	before := folderBytes(t, s.keeper.Store.dir)
	if err := s.keeper.Store.Append(signed); err != nil {
		t.Fatalf("got %v, want a second write of the same digest to change nothing", err)
	}
	name := filepath.Join(s.keeper.Store.dir, nameOf(1, signed.Digest)+payloadSuffix)
	if err := writeOnce(name, []byte(`{"other":true}`)); !errors.Is(err, ErrRewrite) {
		t.Fatalf("got %v, want ErrRewrite", err)
	}
	after := folderBytes(t, s.keeper.Store.dir)
	if len(after) != len(before) || after[filepath.Base(name)] != before[filepath.Base(name)] {
		t.Fatal("got the policy folder changed")
	}
}

// TestAppendKeepsTheChainWhole refuses a digest that is not its payload's, a skipped sequence and a fork, and clears a
// bundle an interrupted append left.
func TestAppendKeepsTheChainWhole(t *testing.T) {
	s := seed(t)
	store := s.keeper.Store
	second := nextOf(t, s.first, withPeople())
	payload := payloadOf(t, second)
	cases := map[string]chain.Signed{
		"a digest of other bytes": {Digest: s.first.Signed.Digest, Payload: payload},
		skippedSequence: signedOf(t, nextOf(t, s.first, func(p *contract.TrustPolicy) {
			p.Sequence = 5
		})),
		"not a policy": {Digest: chain.DigestOf([]byte(`{}`)), Payload: []byte(`{}`)},
	}
	for name, signed := range cases {
		if err := store.Append(signed); err == nil {
			t.Errorf("%s: got it appended", name)
		}
	}
	stray := filepath.Join(store.dir, nameOf(2, chain.DigestOf(payload))+bundleSuffix)
	if err := os.WriteFile(stray, []byte("torn"), 0o600); err != nil {
		t.Fatal(err)
	}
	resent := chain.Signed{Digest: chain.DigestOf(payload), Payload: payload, Bundle: []byte("b")}
	if err := store.Append(resent); err != nil {
		t.Fatalf("got %v, want the stray bundle replaced", err)
	}
	if history := mustHistory(t, store); len(history) != 2 || string(history[1].Bundle) != "b" {
		t.Fatalf("got %d policies, want 2 with the new bundle", len(history))
	}
}

func signedOf(t *testing.T, policy contract.TrustPolicy) chain.Signed {
	t.Helper()
	payload := payloadOf(t, policy)
	return chain.Signed{Digest: chain.DigestOf(payload), Payload: payload}
}

// TestStateNotWritable refuses to open a policy folder the connector cannot write.
func TestStateNotWritable(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := OpenStore(file)
	refusedWith(t, err, chain.CodeStateNotWritable)
	readOnly := t.TempDir()
	if err := os.Mkdir(filepath.Join(readOnly, policiesFolder), 0o500); err != nil {
		t.Fatal(err)
	}
	_, err = OpenStore(readOnly)
	refusedWith(t, err, chain.CodeStateNotWritable)
}

// TestObservedCanary builds observed state from an accepted policy whose reach lists an email and a number, and the
// JSON carries the digest, sequence and counts and neither value.
//
// @obligation AC-7
func TestObservedCanary(t *testing.T) {
	s := seed(t)
	next := nextOf(t, s.first, withPeople(canaryEmail, "+31600000000"))
	if _, _, err := s.keeper.Offer(bundleOf(t, payloadOf(t, next), s.ring.a)); err != nil {
		t.Fatal(err)
	}
	summary := s.keeper.Store.Summary(context.Background())
	if summary == nil || summary.Sequence != 2 || !strings.HasPrefix(summary.Digest, "sha256:") {
		t.Fatalf("got %+v, want the summary of sequence 2", summary)
	}
	want := egret.PolicyCounts{Keys: 3, People: 2, ReachPeople: 0, ReachDomains: 1, Environments: 1}
	if summary.Counts != want {
		t.Fatalf("got %+v, want %+v with no people store", summary.Counts, want)
	}
	want.ReachPeople = 2
	wantPeopleCounted(t, s.keeper.Store, want)
	raw, err := json.Marshal(egret.ObservedState{TrustPolicy: summary})
	if err != nil {
		t.Fatal(err)
	}
	for _, canary := range []string{canaryEmail, "+31600000000", "+31 6 0000 0000", "31600000000", "acme-shop"} {
		if bytes.Contains(raw, []byte(canary)) {
			t.Fatalf("got %s in observed state", canary)
		}
	}
}

// TestSummaryIsLeftOutWithoutAPolicy leaves the summary out before the first policy and when the store does not read.
func TestSummaryIsLeftOutWithoutAPolicy(t *testing.T) {
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if summary := store.Summary(context.Background()); summary != nil {
		t.Fatalf("got %+v, want none", summary)
	}
	torn := filepath.Join(store.dir, "1-"+strings.Repeat("a", 64)+payloadSuffix)
	if err := os.WriteFile(torn, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if summary := store.Summary(context.Background()); summary != nil {
		t.Fatalf("got %+v, want none from a store that does not read", summary)
	}
	if _, err := SummaryOf(chain.Signed{Payload: []byte("[")}); err == nil {
		t.Fatal("got a summary of bytes that are not a policy")
	}
}

// TestTwoWritersNeverForkTheChain proves two stores over one state volume, as the server and break glass run them,
// append one next policy between them: the second continuation of the same policy is ErrRewrite, and a folder that
// holds two policies of one sequence is reported rather than read in an order the sort picks.
func TestTwoWritersNeverForkTheChain(t *testing.T) {
	s := seed(t)
	other, err := OpenStore(filepath.Dir(s.keeper.Store.dir))
	if err != nil {
		t.Fatal(err)
	}
	first := signedOf(t, nextOf(t, s.first, withPeople()))
	second := signedOf(t, nextOf(t, s.first, withPeople("ops@acme-shop.com")))
	if err := s.keeper.Store.Append(first); err != nil {
		t.Fatal(err)
	}
	if err := other.Append(second); !errors.Is(err, ErrRewrite) {
		t.Fatalf("got %v, want the second continuation refused", err)
	}
	forked := filepath.Join(other.dir, nameOf(2, second.Digest))
	for suffix, raw := range map[string][]byte{payloadSuffix: second.Payload, bundleSuffix: second.Bundle} {
		if err := os.WriteFile(forked+suffix, raw, fileMode); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := other.History(); err == nil || !strings.Contains(err.Error(), "forked") {
		t.Fatalf("got %v, want the fork reported", err)
	}
}

// TestAppendNeedsItsLockFile proves an append whose lock file cannot be opened writes nothing.
func TestAppendNeedsItsLockFile(t *testing.T) {
	s := seed(t)
	lock := filepath.Join(s.keeper.Store.dir, lockName)
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(lock, folderMode); err != nil {
		t.Fatal(err)
	}
	if err := s.keeper.Store.Append(signedOf(t, nextOf(t, s.first, withPeople()))); err == nil {
		t.Fatal("got a policy appended without its lock")
	}
	if history := mustHistory(t, s.keeper.Store); len(history) != 1 {
		t.Fatalf("got %d policies, want the first alone", len(history))
	}
}

// wantPeopleCounted proves the observed summary counts reach people from the people document the store holds.
func wantPeopleCounted(t *testing.T, store *Store, want egret.PolicyCounts) {
	t.Helper()
	people := &seams.FakePeopleStore{}
	canaries := []string{canaryEmail, "+31600000000"}
	digest := chain.DigestOf([]byte(strings.Join(canaries, "\n")))
	if err := people.Put(context.Background(), seams.PeopleDocument{Digest: digest, People: canaries}); err != nil {
		t.Fatal(err)
	}
	clock := func() time.Time { return time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC) }
	if summary := store.ObservedWith(clock, people)(context.Background()); summary == nil || summary.Counts != want {
		t.Fatalf("got %+v, want %+v counted from the people document", summary, want)
	}
}
