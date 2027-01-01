/** Runs the eval cases of an agent: three times each on the real models for a score, or once on fakes for a check. */
import { matches, type CaseRunner, type Observed } from '../run-case.js'
import type { EvalCase } from './eval-cases.js'
import type { CaseScore, Money } from './score.js'

/** What a round of runs came to: each case, and what a run cost on average when every cost is known. */
export interface Measured {
  readonly cases: readonly CaseScore[]
  readonly cost: Money | null
}

/** One round: the agent, its cases and how often each runs. */
export interface Round {
  readonly root: string
  readonly agent: string
  readonly cases: readonly EvalCase[]
  readonly tries: number
}

/** The average of the costs, or null when one is unknown or they are in two currencies; a free run counts as 0. */
function averageOf(costs: readonly Observed['cost'][]): Money | null {
  const known = costs.filter((cost) => cost !== undefined)
  if (known.length < costs.length || known.length === 0) return null
  const currencies = new Set(known.filter((one) => one.amount > 0).map((one) => one.currency))
  if (currencies.size > 1) return null
  const [currency = known[0]?.currency ?? ''] = [...currencies]
  return { amount: known.reduce((sum, one) => sum + one.amount, 0) / known.length, currency }
}

/** Runs each case of a round and counts the runs that ended as the case expects. */
export async function measure(round: Round, runCase: CaseRunner): Promise<Measured> {
  const { root, agent, tries } = round
  const cases: CaseScore[] = []
  const costs: Observed['cost'][] = []
  for (const { name, input, expected } of round.cases) {
    let passes = 0
    for (let turn = 0; turn < tries; turn += 1) {
      const seen = await runCase({ root, agent, input, name })
      costs.push(seen.cost)
      if (matches(expected, seen)) passes += 1
    }
    cases.push({ case: name, passes, tries })
  }
  return { cases, cost: averageOf(costs) }
}
