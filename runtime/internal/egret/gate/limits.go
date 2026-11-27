package gate

import (
	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/policy/planlimit"
)

// checkLimits is CheckLimits. A policy with no limits is unlimited. Otherwise the environments the policy names must
// not exceed limits.max_environments (exactly the maximum is accepted), and an environment the policy does not name
// yet counts as one more, so a desired state naming an environment beyond the limit is refused the same way. The
// refusal is planlimit.Error, whose sentence carries the number from the policy.
func checkLimits(current contract.TrustPolicy, environment string) error {
	if current.Limits == nil {
		return nil
	}
	named := planlimit.Environments(current)
	if _, ok := current.Environments[environment]; !ok {
		named++
	}
	if named > current.Limits.MaxEnvironments {
		return planlimit.Error{Max: current.Limits.MaxEnvironments}
	}
	return nil
}
