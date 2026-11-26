package policy

import (
	"errors"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// PlanLimitError is the refusal plan-limit-environments with the plan's own number. Its code is the route and chain
// code; Sentence says the fix with the number taken from the policy's limits.max_environments, never one written in
// code. The plan limits are customer-signed for now (High Table ruling), so the number is the one the policy carries.
type PlanLimitError struct {
	Max int64
}

// Error gives the reason code, as every refusal does.
func (e PlanLimitError) Error() string {
	return chain.CodePlanLimitEnvironments
}

// Sentence is the sentence that says the fix, with the plan's number.
func (e PlanLimitError) Sentence() string {
	return chain.PlanLimitSentence(e.Max)
}

// Unwrap makes the error a named refusal, so errors.As finds egret.Refusal and counts it by its code.
func (e PlanLimitError) Unwrap() error {
	return chain.Refuse(chain.CodePlanLimitEnvironments)
}

// SentenceOf is the sentence of a plan limit refusal anywhere in err's chain, and false for any other error.
func SentenceOf(err error) (string, bool) {
	var limit PlanLimitError
	if errors.As(err, &limit) {
		return limit.Sentence(), true
	}
	return "", false
}

// Environments is how many environments a policy names.
func Environments(policy contract.TrustPolicy) int64 {
	return int64(len(policy.Environments))
}

// CheckPlanLimits refuses a policy that names more environments than its own limits.max_environments allows, with
// plan-limit-environments. Exactly the maximum is accepted; a policy with no limits is unlimited.
func CheckPlanLimits(policy contract.TrustPolicy) error {
	if policy.Limits == nil || Environments(policy) <= policy.Limits.MaxEnvironments {
		return nil
	}
	return PlanLimitError{Max: policy.Limits.MaxEnvironments}
}
