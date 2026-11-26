// Package planlimit holds a trust policy to the plan limit it carries: how many environments it may name.
package planlimit

import (
	"errors"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// Error is the refusal plan-limit-environments with the plan's own number. Its code is the route and chain
// code; Sentence says the fix with the number taken from the policy's limits.max_environments, never one written in
// code. The plan limits are customer-signed for now (High Table ruling), so the number is the one the policy carries.
type Error struct {
	Max int64
}

// Error gives the reason code, as every refusal does.
func (e Error) Error() string {
	return chain.CodePlanLimitEnvironments
}

// Sentence is the sentence that says the fix, with the plan's number.
func (e Error) Sentence() string {
	return chain.PlanLimitSentence(e.Max)
}

// Unwrap makes the error a named refusal, so errors.As finds egret.Refusal and counts it by its code.
func (e Error) Unwrap() error {
	return chain.Refuse(chain.CodePlanLimitEnvironments)
}

// SentenceOf is the sentence of a plan limit refusal anywhere in err's chain, and false for any other error.
func SentenceOf(err error) (string, bool) {
	var limit Error
	if errors.As(err, &limit) {
		return limit.Sentence(), true
	}
	return "", false
}

// Environments is how many environments a policy names.
func Environments(policy contract.TrustPolicy) int64 {
	return int64(len(policy.Environments))
}

// Check refuses a policy that names more environments than its own limits.max_environments allows, with
// plan-limit-environments. Exactly the maximum is accepted; a policy with no limits is unlimited.
func Check(policy contract.TrustPolicy) error {
	if policy.Limits == nil || Environments(policy) <= policy.Limits.MaxEnvironments {
		return nil
	}
	return Error{Max: policy.Limits.MaxEnvironments}
}
