/**
 * The score of an agent on its eval cases: the share of cases that pass every one of three runs (pass^3), held
 * against the level the agent must reach, and its cost per run held against the last score the gate took.
 */
import type { AgentManifest } from '@baori/contract'

/** How often a measured case runs: it counts only when every run passes. */
export const TRIES = 3

/** The level each risk asks for when agent.yaml declares none. */
const LEVELS: Readonly<Record<AgentManifest['risk'], number>> = {
  low: 0.8,
  medium: 0.9,
  high: 0.95,
}

/** A cost rise above this many percent needs a better score. */
const MOST_RISE = 20

/** An amount of money in one currency. */
export interface Money {
  readonly amount: number
  readonly currency: string
}

/** One case with how many of its runs passed. */
export interface CaseScore {
  readonly case: string
  readonly passes: number
  readonly tries: number
}

/** One measurement on the real models, tied by its digest to the plan, the models and the cases it was made on. */
export interface Score {
  readonly digest: string
  readonly measured_at: string
  readonly cases: readonly CaseScore[]
  /** What one run costs on average, or null when the cost of a run is not known. */
  readonly cost: Money | null
}

/** The last measurement of an agent, and the score before it that the gate took. */
export interface Kept {
  readonly measured: Score
  readonly baseline?: Score
}

/** The level an agent must reach, and what says so. */
export interface Level {
  readonly number: number
  readonly from: 'agent.yaml' | 'risk'
}

/** What the gate says of one agent. Only a measured score blocks. */
export interface EvalVerdict {
  readonly agent: string
  readonly state: 'passed' | 'blocked' | 'not-measured'
  readonly level: number
  readonly score?: number
  readonly lines: readonly string[]
}

/** The level of an agent: the declared reliability, else the one of its risk. */
export function levelOf(manifest: Pick<AgentManifest, 'risk' | 'evals'>): Level {
  const declared = manifest.evals?.reliability
  if (declared !== undefined) return { number: declared, from: 'agent.yaml' }
  return { number: LEVELS[manifest.risk], from: 'risk' }
}

const passedAll = (one: CaseScore): boolean => one.passes === one.tries

/** The share of cases that passed all their runs. */
const shareOf = ({ cases }: Pick<Score, 'cases'>): number =>
  cases.filter(passedAll).length / cases.length

/** An amount in whole billionths, so two sums that print the same compare the same. */
const billionths = (amount: number): number => Math.round(amount * 1e9)

const roseTooMuch = (now: Money, before: Money): boolean =>
  billionths(now.amount) * 100 > billionths(before.amount) * (100 + MOST_RISE)

/** Money as a person reads it. */
export const spoken = ({ amount, currency }: Money): string =>
  `${String(Number(amount.toFixed(6)))} ${currency}`

const numberOf = (share: number): string => String(Number(share.toFixed(3)))

/** Why a cost rise blocks, or nothing: an unknown cost on either side says nothing about a rise. */
function costProblem(agent: string, { measured, baseline }: Kept): string | undefined {
  const now = measured.cost
  const before = baseline?.cost ?? null
  if (baseline === undefined || now === null || before === null) return undefined
  if (now.currency !== before.currency || !roseTooMuch(now, before)) return undefined
  if (shareOf(measured) > shareOf(baseline)) return undefined
  return (
    `${agent}: blocked. A run costs ${spoken(now)}, more than ${String(MOST_RISE)} percent above ` +
    `the ${spoken(before)} of the score before, and the score of ${numberOf(shareOf(measured))} ` +
    `is no better than ${numberOf(shareOf(baseline))}.`
  )
}

/** Why a score blocks, or nothing. */
function levelProblem(agent: string, { measured }: Kept, level: Level): string | undefined {
  const share = shareOf(measured)
  if (share >= level.number) return undefined
  const from = level.from === 'risk' ? 'the level of its risk' : 'evals.reliability in agent.yaml'
  return (
    `${agent}: blocked. It scores ${numberOf(share)} and its level is ${numberOf(level.number)}, ` +
    `${from}. The score is the share of cases that pass all ${String(TRIES)} runs.`
  )
}

const failing = ({ cases }: Score): string[] =>
  cases
    .filter((one) => !passedAll(one))
    .map((one) => `  ${one.case}: passed ${String(one.passes)} of ${String(one.tries)} tries.`)

/** The command that measures an agent on its real models. */
export const measureCommand = (agent: string): string =>
  `npx baori test --evals --agent ${agent} --live`

/** Judges a score that was measured on what is about to be released. */
export function judged(agent: string, kept: Kept, level: Level): EvalVerdict {
  const score = shareOf(kept.measured)
  const problems = [levelProblem(agent, kept, level), costProblem(agent, kept)].filter(
    (one) => one !== undefined,
  )
  const passed = `${agent}: passed with ${numberOf(score)} at a level of ${numberOf(level.number)}.`
  return {
    agent,
    state: problems.length > 0 ? 'blocked' : 'passed',
    level: level.number,
    score,
    lines: [
      ...(problems.length > 0 ? problems : [passed]),
      ...failing(kept.measured),
      ...(problems.length > 0 ? [`  Next: change the agent, then ${measureCommand(agent)}.`] : []),
    ],
  }
}

/**
 * The measurement to keep: the one before becomes the baseline only when its cost did not block it, and one with an
 * unknown cost only when none before it had a known one, so a rise is held against the last cost anybody knew.
 */
export function keptAfter(agent: string, measured: Score, before: Kept | undefined): Kept {
  if (before === undefined) return { measured }
  const forgets = before.measured.cost === null && (before.baseline?.cost ?? null) !== null
  const taken =
    !forgets &&
    before.measured.digest !== measured.digest &&
    costProblem(agent, before) === undefined
  const baseline = taken ? before.measured : before.baseline
  return { measured, ...(baseline === undefined ? {} : { baseline }) }
}
