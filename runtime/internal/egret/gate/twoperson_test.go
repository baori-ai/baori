package gate

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

func twoPersonOn(p *contract.TrustPolicy) {
	p.Production.TwoPersonRule = true
}

func authors(unmatched int64, persons ...string) *contract.ReleaseSourceAuthors {
	out := &contract.ReleaseSourceAuthors{Persons: []contract.Ulid{}, Unmatched: unmatched}
	for _, person := range persons {
		out.Persons = append(out.Persons, contract.Ulid(person))
	}
	return out
}

// @obligation AC-32
// TestTwoPersonRule proves AC-32: with two_person_rule on, an approval signed by the staging signer's own person and
// one whose signer is a commit author in source.authors.persons are each refused with production-two-person and
// counted under the approval class, while an approval with one signer who is neither is admitted.
func TestTwoPersonRule(t *testing.T) {
	cases := []struct {
		name     string
		authors  *contract.ReleaseSourceAuthors
		approver func(keyRing) []testKey
		want     string
	}{
		{"the staging signer's person approves", authors(0, personB), func(r keyRing) []testKey {
			return []testKey{r.a}
		}, CodeTwoPerson},
		{"a commit author approves", authors(0, personC), func(r keyRing) []testKey {
			return []testKey{r.c}
		}, CodeTwoPerson},
		{"a person who is neither approves", authors(0, personB), func(r keyRing) []testKey {
			return []testKey{r.c}
		}, admitted},
		{"the staging signer's person and another person approve", authors(0), func(r keyRing) []testKey {
			return []testKey{r.a, r.c}
		}, admitted},
	}
	for _, c := range cases {
		w := newWorld(t, Production, twoPersonOn)
		payload := w.release(rel{authors: c.authors})
		approval := w.approval(statement{sequence: 1, releases: []string{digestOf(payload)}}, c.approver(w.ring)...)
		err := w.admit(payload, imageA, approval, w.ring.test, w.ring.b)
		wantCode(t, c.name, err, c.want)
		if c.want != admitted && apply.ClassOf(c.want) != chain.ClassApproval {
			t.Fatalf("%s: counted under %s", c.name, apply.ClassOf(c.want))
		}
	}
}

// @obligation AC-54
// TestUnmatchedBlocks proves the server half of AC-54: with two_person_rule on, a release whose
// source.authors.unmatched is 1, or that lists no authors at all, is refused for production with
// production-author-unmatched, since an unmatched author never counts as nobody; with the rule off it is admitted.
func TestUnmatchedBlocks(t *testing.T) {
	cases := []struct {
		name    string
		change  func(*contract.TrustPolicy)
		authors *contract.ReleaseSourceAuthors
		want    string
	}{
		{"one unmatched author", twoPersonOn, authors(1, personB), CodeAuthorUnmatched},
		{"no authors listed", twoPersonOn, nil, CodeAuthorUnmatched},
		{"one unmatched author with the rule off", nil, authors(1, personB), admitted},
	}
	for _, c := range cases {
		w := newWorld(t, Production, c.change)
		payload := w.release(rel{authors: c.authors})
		wantCode(t, c.name, w.promote(payload, statement{sequence: 1, releases: []string{digestOf(payload)}}), c.want)
	}
}

// @obligation AC-6
// TestTwoPersonComparesPersonsWithoutCase proves the two-person rule compares person ids without case: an approver
// whose key names a commit author's person in lower case is that author, so the approval is production-two-person.
func TestTwoPersonComparesPersonsWithoutCase(t *testing.T) {
	ring := newRing(t)
	current := basePolicy(ring)
	lower := ring.c.entry
	lower.Person = contract.Ulid(strings.ToLower(personB))
	current.Keys = []contract.TrustPolicyKeysItem{ring.a.entry, lower}
	err := twoPerson(twoPersonInput{
		rule: true, authors: authors(0, personB), staging: personA, approvers: []string{string(lower.KeyID)},
		policy: current,
	})
	wantCode(t, "an author's person in lower case approves", err, CodeTwoPerson)
}
