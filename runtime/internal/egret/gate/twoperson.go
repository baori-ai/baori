package gate

import (
	"slices"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policy"
)

// twoPersonInput is what the two-person rule reads: whether the policy sets it, the release's commit authors as
// person ulids with the count of unmatched ones, the staging signer's person ("" for a CI identity), the key ids of
// the approval's signers and the current policy that binds each key to its person.
type twoPersonInput struct {
	rule      bool
	authors   *contract.ReleaseSourceAuthors
	staging   string
	approvers []string
	policy    contract.TrustPolicy
}

// twoPerson is the two-person rule on the server (AF-D78). With production.two_person_rule on, a release whose
// authors are not listed, or that has an author the people map did not match, is refused with
// production-author-unmatched: an unmatched author never counts as nobody. The approval needs at least one signer
// whose person is neither the staging signer's nor any commit author's, else production-two-person.
func twoPerson(in twoPersonInput) error {
	if !in.rule {
		return nil
	}
	if in.authors == nil || in.authors.Unmatched > 0 {
		return chain.Refuse(CodeAuthorUnmatched)
	}
	excluded := []string{in.staging}
	for _, person := range in.authors.Persons {
		excluded = append(excluded, string(person))
	}
	for _, approver := range in.approvers {
		person := personOf(approver, in.policy)
		if person != "" && !slices.ContainsFunc(excluded, func(other string) bool {
			return policy.SamePerson(other, person)
		}) {
			return nil
		}
	}
	return chain.Refuse(CodeTwoPerson)
}
