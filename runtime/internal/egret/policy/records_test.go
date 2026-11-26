package policy

import (
	"context"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// peopleWorld is a people store holding two people documents of staging: the first lists one person, the second the
// same person in another case and one more.
func peopleWorld(t *testing.T) (*seams.FakePeopleStore, contract.Digest, contract.Digest) {
	t.Helper()
	store := &seams.FakePeopleStore{}
	first, second := chain.DigestOf([]byte("first")), chain.DigestOf([]byte("second"))
	for digest, people := range map[string][]string{
		first:  {"qa.lead@acme-shop.com"},
		second: {"QA.Lead@acme-shop.com", "dev@acme-shop.com"},
	} {
		if err := store.Put(context.Background(), seams.PeopleDocument{Digest: digest, People: people}); err != nil {
			t.Fatal(err)
		}
	}
	return store, contract.Digest(first), contract.Digest(second)
}

func withDocument(policy contract.TrustPolicy, digest contract.Digest) contract.TrustPolicy {
	environments := cloneEnvironments(policy.Environments)
	staging := environments["staging"]
	staging.Reach.PeopleDocument = digest
	environments["staging"] = staging
	policy.Environments = environments
	return policy
}

// @obligation UE-07
// TestUE07ReachPeopleAreCountedFromThePeopleDocument proves the summary counts reach people from the people document
// the store holds, and counts none with no store, no document named or a document the store does not hold.
func TestUE07ReachPeopleAreCountedFromThePeopleDocument(t *testing.T) {
	store, _, second := peopleWorld(t)
	policy := withDocument(basePolicy(newRing(t)), second)
	payload := payloadOf(t, policy)
	signed := chain.Signed{Digest: chain.DigestOf(payload), Payload: payload}
	summary, err := SummaryWith(context.Background(), signed, store)
	failIf(t, err != nil || summary.Counts.ReachPeople != 2 || summary.Counts.ReachDomains != 1,
		"got %+v, %v, want 2 reach people from the document", summary, err)
	reach := policy.Environments["staging"].Reach
	if got := ReachPeopleOf(context.Background(), reach, nil); got != 0 {
		t.Fatalf("got %d with no store, want 0", got)
	}
	reach.PeopleDocument = ""
	if got := ReachPeopleOf(context.Background(), reach, store); got != 0 {
		t.Fatalf("got %d with no document named, want 0", got)
	}
	reach.PeopleDocument = contract.Digest(chain.DigestOf([]byte("not held")))
	if got := ReachPeopleOf(context.Background(), reach, store); got != 0 {
		t.Fatalf("got %d for a document not held, want 0", got)
	}
}

// @obligation UE-07
// TestUE07ANewPeopleDocumentThatAddsPeopleIsAWidening proves PeopleAdded counts the people a new people document adds
// over the one it replaces (the same person in another case is not new), counts none when the document is unchanged,
// and refuses to guess when a document is not held.
func TestUE07ANewPeopleDocumentThatAddsPeopleIsAWidening(t *testing.T) {
	store, first, second := peopleWorld(t)
	base := basePolicy(newRing(t))
	current, next := withDocument(base, first), withDocument(base, second)
	ctx := context.Background()
	for _, c := range []struct {
		name          string
		before, after contract.TrustPolicy
		want          int
	}{
		{"a new document", current, next, 1},
		{"a narrowing", next, current, 0},
		{"the same document", current, current, 0},
		{"a first document", withDocument(base, ""), next, 2},
	} {
		added, err := PeopleAdded(ctx, c.before, c.after, store)
		failIf(t, err != nil || added != c.want, "%s: got %d, %v, want %d added", c.name, added, err, c.want)
	}
	missing := withDocument(base, contract.Digest(chain.DigestOf([]byte("not held"))))
	_, err := PeopleAdded(ctx, current, missing, store)
	failIf(t, !errors.Is(err, seams.ErrNotFound), "got %v for a new document not held, want ErrNotFound", err)
	_, err = PeopleAdded(ctx, missing, next, store)
	failIf(t, !errors.Is(err, seams.ErrNotFound), "got %v for an earlier document not held, want ErrNotFound", err)
}

// @obligation UE-07
// TestUE07TheTestKeyMayOnlyMoveThePeopleDocument proves the silent test key's one change is a new people_document
// digest with nothing else changed, and a change that also moves the dates, adds an environment or changes nothing is
// not that change.
func TestUE07TheTestKeyMayOnlyMoveThePeopleDocument(t *testing.T) {
	_, first, second := peopleWorld(t)
	base := basePolicy(newRing(t))
	current, next := withDocument(base, first), withDocument(base, second)
	failIf(t, !addsPeopleInDomain(current, next), "got a people document change refused to the test key")
	failIf(t, addsPeopleInDomain(current, current), "got no change accepted as a people document change")
	moved := next
	moved.ExpiresAt = "2027-07-01T09:00:00Z"
	failIf(t, addsPeopleInDomain(current, moved), "got a change that moves the dates accepted")
	wider := next
	wider.Environments = cloneEnvironments(next.Environments)
	wider.Environments["qa"] = next.Environments["staging"]
	failIf(t, addsPeopleInDomain(current, wider), "got a change that adds an environment accepted")
	renamed := next
	renamed.Environments = map[string]contract.TrustPolicyEnvironmentsValue{"qa": next.Environments["staging"]}
	failIf(t, addsPeopleInDomain(current, renamed), "got a change that renames an environment accepted")
}

// failIf fails the test with the message when bad is true.
func failIf(t *testing.T, bad bool, format string, args ...any) {
	t.Helper()
	if bad {
		t.Fatalf(format, args...)
	}
}
