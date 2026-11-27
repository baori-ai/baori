import type { Problem } from '../validate.js'

/**
 * The C10 rules a JSON Schema cannot say, checked after the schema passes: each calls pair appears once, both of its
 * environments are in the policy, and no environment runs more a day than the plan allows. Each refusal names its
 * C10 chain code, so the TypeScript check, the Go policy check and the C10 kit give the same answer.
 */

/** The chain codes of the C10 rules that sit beside the schema. */
export const policyRuleCodes = [
  'policy-calls-duplicate',
  'policy-calls-unknown-environment',
  'policy-runs-over-limit',
] as const

export type PolicyRuleCode = (typeof policyRuleCodes)[number]

/** One broken policy rule: its chain code, where it is, and a sentence that says the fix. */
export interface PolicyRuleProblem extends Problem {
  code: PolicyRuleCode
}

interface CallsPair {
  caller_environment: string
  callee_environment: string
}

interface PolicyShape {
  environments: Record<string, { max_runs_per_day: number }>
  limits?: { max_runs_per_day?: number }
  calls?: CallsPair[]
}

const callsProblems = (policy: PolicyShape): PolicyRuleProblem[] => {
  const known = new Set(['production', ...Object.keys(policy.environments)])
  const seen = new Set<string>()
  const found: PolicyRuleProblem[] = []
  for (const [at, pair] of (policy.calls ?? []).entries()) {
    const key = `${pair.caller_environment}\u0000${pair.callee_environment}`
    if (seen.has(key)) {
      found.push({
        code: 'policy-calls-duplicate',
        path: `/calls/${String(at)}`,
        message: `calls names ${pair.caller_environment} to ${pair.callee_environment} twice. Keep one entry for each pair.`,
      })
    }
    seen.add(key)
    for (const side of ['caller_environment', 'callee_environment'] as const) {
      if (!known.has(pair[side])) {
        found.push({
          code: 'policy-calls-unknown-environment',
          path: `/calls/${String(at)}/${side}`,
          message: `calls names ${pair[side]}, which is not an environment of this policy. Add it or remove the entry.`,
        })
      }
    }
  }
  return found
}

const runsProblems = (policy: PolicyShape): PolicyRuleProblem[] => {
  const ceiling = policy.limits?.max_runs_per_day
  if (ceiling === undefined) return []
  return Object.entries(policy.environments)
    .filter(([, environment]) => environment.max_runs_per_day > ceiling)
    .map(([name, environment]) => ({
      code: 'policy-runs-over-limit' as const,
      path: `/environments/${name}/max_runs_per_day`,
      message: `${name} allows ${String(environment.max_runs_per_day)} runs a day, but the plan allows ${String(ceiling)}. Lower it.`,
    }))
}

/** The C10 rules beside the schema that a policy breaks, for a policy that already passed the schema. */
export function policyRuleProblems(policy: unknown): PolicyRuleProblem[] {
  const shape = policy as PolicyShape
  return [...callsProblems(shape), ...runsProblems(shape)]
}
