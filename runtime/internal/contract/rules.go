package contract

import (
	"fmt"
	"sort"
	"strconv"
)

// The C10 chain codes of the rules a JSON Schema cannot say. packages/contract/src/pinning/policy-rules.ts holds the
// same rules and codes, so a policy gets the same answer in TypeScript, in Go and from the C10 kit.
const (
	// CodePolicyCallsDuplicate refuses a calls block that names one (caller, callee) pair twice.
	CodePolicyCallsDuplicate = "policy-calls-duplicate"
	// CodePolicyCallsUnknownEnvironment refuses a calls entry naming an environment the policy does not hold.
	CodePolicyCallsUnknownEnvironment = "policy-calls-unknown-environment"
	// CodePolicyRunsOverLimit refuses an environment whose max_runs_per_day is above limits.max_runs_per_day.
	CodePolicyRunsOverLimit = "policy-runs-over-limit"
)

// PolicyRuleCodes lists the codes of the C10 rules beside the schema.
func PolicyRuleCodes() []string {
	return []string{CodePolicyCallsDuplicate, CodePolicyCallsUnknownEnvironment, CodePolicyRunsOverLimit}
}

// RuleProblem is one broken C10 rule: its chain code, where it is and a sentence that says the fix.
type RuleProblem struct {
	Code    string
	Path    string
	Message string
}

// PolicyRuleProblems gives the C10 rules beside the schema that a policy breaks, for a policy that already passed the
// writer schema: each calls pair once, both of its environments in the policy, no environment over the plan's runs.
func PolicyRuleProblems(policy TrustPolicy) []RuleProblem {
	return append(callsProblems(policy), runsProblems(policy)...)
}

func callsProblems(policy TrustPolicy) []RuleProblem {
	known := map[string]bool{"production": true}
	for name := range policy.Environments {
		known[name] = true
	}
	seen := map[[2]string]bool{}
	var found []RuleProblem
	for at, pair := range policy.Calls {
		path := "/calls/" + strconv.Itoa(at)
		key := [2]string{pair.CallerEnvironment, pair.CalleeEnvironment}
		if seen[key] {
			found = append(found, RuleProblem{
				Code: CodePolicyCallsDuplicate, Path: path,
				Message: fmt.Sprintf("calls names %s to %s twice. Keep one entry for each pair.", key[0], key[1]),
			})
		}
		seen[key] = true
		sides := [][2]string{
			{"caller_environment", pair.CallerEnvironment},
			{"callee_environment", pair.CalleeEnvironment},
		}
		for _, side := range sides {
			if !known[side[1]] {
				found = append(found, RuleProblem{
					Code: CodePolicyCallsUnknownEnvironment, Path: path + "/" + side[0],
					Message: fmt.Sprintf(
						"calls names %s, which is not an environment of this policy. Add it or remove the entry.", side[1]),
				})
			}
		}
	}
	return found
}

func runsProblems(policy TrustPolicy) []RuleProblem {
	if policy.Limits == nil || policy.Limits.MaxRunsPerDay == nil {
		return nil
	}
	ceiling := *policy.Limits.MaxRunsPerDay
	names := make([]string, 0, len(policy.Environments))
	for name := range policy.Environments {
		names = append(names, name)
	}
	sort.Strings(names)
	var found []RuleProblem
	for _, name := range names {
		if runs := policy.Environments[name].MaxRunsPerDay; runs > ceiling {
			found = append(found, RuleProblem{
				Code: CodePolicyRunsOverLimit, Path: "/environments/" + name + "/max_runs_per_day",
				Message: fmt.Sprintf("%s allows %d runs a day, but the plan allows %d. Lower it.", name, runs, ceiling),
			})
		}
	}
	return found
}
