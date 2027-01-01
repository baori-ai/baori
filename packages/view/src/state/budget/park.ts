import { refOf, stringOf, type Value } from '../reduce-approval.js'
import type { RunState } from '../run-state.js'
import { moneyWords, personName } from '../story/words.js'
import { estimateWords } from './estimate.js'

/** A person's word on a run parked at its budget, as the guard recorded it. */
export interface BudgetAnswer {
  readonly by: string
  readonly stopped: boolean
  /** True while the stop waits for a person's word on a write that was sent with no answer. */
  readonly waits?: boolean
  /** Set when the person let the parked step finish: allowed until the run stopped after that step, then ended. */
  readonly finish?: 'allowed' | 'ended'
  readonly old?: number
  readonly new?: number
}

/** A run waiting at its run or month budget for a person to raise the limit, let its step finish or stop it. */
export interface BudgetPark {
  readonly path: string
  readonly envelope: string
  readonly field: string
  readonly currency?: string
  readonly spent: number
  readonly limit?: number
  readonly most?: number
  readonly sentence: string
  /** What the work left would cost, as the guard said it when the run parked, or why that is unknown. */
  readonly estimate?: string
  readonly answer?: BudgetAnswer
}

const asValue = (value: unknown): Value =>
  typeof value === 'object' && value !== null ? (value as Value) : {}

const numberIn = (value: unknown): number | undefined =>
  typeof value === 'number' && Number.isFinite(value) ? value : undefined

/** The amount of one field of a cost or a limit: money in its currency, or tokens in and out together. */
export const fieldAmount = (value: unknown, field: string): number | undefined => {
  const held = asValue(value)
  if (field === 'money') return numberIn(asValue(held.money).amount)
  const tokens = numberIn(held.tokens)
  if (tokens !== undefined) return tokens
  const tokensIn = numberIn(held.tokensIn)
  const tokensOut = numberIn(held.tokensOut)
  return tokensIn === undefined && tokensOut === undefined
    ? undefined
    : (tokensIn ?? 0) + (tokensOut ?? 0)
}

const currencyIn = (value: Value): string | undefined =>
  [value.budget, value.runTotal, value.most]
    .map((held) => stringOf(asValue(asValue(held).money), 'currency'))
    .find((currency) => currency !== undefined)

const optional = <K extends string, T>(key: K, value: T | undefined) =>
  (value === undefined ? {} : { [key]: value }) as Partial<Record<K, T>>

/** The park a run.parked event with the budget reason records. */
export const parkOf = (value: Value): BudgetPark => {
  const field = stringOf(value, 'field') ?? 'money'
  return {
    path: refOf(value)?.path ?? '',
    envelope: stringOf(value, 'envelope') ?? 'run',
    field,
    spent: fieldAmount(value.runTotal, field) ?? 0,
    sentence: stringOf(value, 'sentence') ?? '',
    ...optional('currency', currencyIn(value)),
    ...optional('limit', fieldAmount(value.budget, field)),
    ...optional('most', fieldAmount(value.most, field)),
    ...optional('estimate', estimateWords(value)),
  }
}

/** The person's answer on a budget.raised or a budget.stopped that names who stopped the run. */
export const answerOf = (value: Value, stopped: boolean): BudgetAnswer | undefined => {
  const by = stringOf(value, 'by')
  if (by === undefined) return undefined
  return {
    by,
    stopped,
    ...optional('old', numberIn(value.old)),
    ...optional('new', numberIn(value.new)),
  }
}

/** The person's word on a budget.finish_allowed: the parked step may finish, and then the run ends. */
export const finishOf = (value: Value): BudgetAnswer | undefined => {
  const by = stringOf(value, 'by')
  return by === undefined ? undefined : { by, stopped: false, finish: 'allowed' }
}

/** A stop as it reads after what was answered before it: the end of a finish, or a stop of its own. */
export const stopAfter = (
  before: BudgetAnswer | undefined,
  stop: BudgetAnswer | undefined,
): BudgetAnswer | undefined =>
  stop === undefined || before?.finish === undefined ? stop : { ...stop, finish: 'ended' }

/** The run with its budget answer landed, when it was parked at its budget. */
export const answered = (run: RunState, answer: BudgetAnswer | undefined): RunState =>
  run.budget === undefined || answer === undefined
    ? run
    : { ...run, budget: { ...run.budget, answer } }

/** The run with its stop waiting for the word on a sent write, or waiting no longer; any other run as it was. */
export const stopWaits = (run: RunState, waits: boolean): RunState => {
  const answer = run.budget?.answer
  return answer?.stopped === true ? answered(run, { ...answer, waits }) : run
}

/** An amount of the budget's own field: money in its currency, or a number of tokens. */
export const amountWords = (park: BudgetPark, amount: number | undefined): string =>
  park.field === 'money'
    ? moneyWords(amount, park.currency)
    : `${moneyWords(amount, undefined)} tokens`

/** Which budget was reached, and what was spent against its limit. */
export const reachedWords = (park: BudgetPark): string => {
  const limit = park.limit === undefined ? '' : ` of its ${amountWords(park, park.limit)} limit`
  return `The ${park.envelope} ${park.field} budget is reached: ${amountWords(park, park.spent)} spent${limit}.`
}

/** What landed after a person raised the limit, let the step finish or stopped the run. */
export const landedWords = (park: BudgetPark, answer: BudgetAnswer): string => {
  const who = personName(answer.by)
  if (answer.finish === 'allowed') return `${who} let this step finish. The run ends after it.`
  if (answer.finish === 'ended')
    return `${who} let only that step finish, so the run stopped after it.`
  if (answer.waits === true)
    return `${who} asked to stop the run at its ${park.envelope} budget. It stops once a person says what became of the write that was sent.`
  if (answer.stopped) return `${who} stopped the run at its ${park.envelope} budget.`
  return `${who} raised the ${park.envelope} ${park.field} limit from ${amountWords(park, answer.old)} to ${amountWords(park, answer.new)}. The run goes on.`
}

/** Why the parked step cannot be let finish, or nothing when something is left under the most. */
export const finishProblem = (park: BudgetPark): string | undefined =>
  park.most !== undefined && park.spent >= park.most
    ? `Nothing is left for this step: ${amountWords(park, park.spent)} is spent, and this agent allows at most ${amountWords(park, park.most)}.`
    : undefined

/** Why a typed new limit cannot be sent, in a plain sentence, or nothing when it can. */
export const raiseProblem = (typed: string, park: BudgetPark): string | undefined => {
  const text = typed.trim()
  if (text === '') return 'Enter the new limit.'
  const value = Number(text)
  if (!Number.isFinite(value)) return 'The new limit must be a number, such as 5.'
  if (value <= park.spent)
    return `The new limit must be above the ${amountWords(park, park.spent)} spent so far.`
  if (park.most !== undefined && value > park.most)
    return `The new limit can be at most ${amountWords(park, park.most)}, the highest this agent allows.`
  return undefined
}

/** The park as it stood before anyone answered, for a replay at the wait. */
export const waitingPark = (park: BudgetPark | undefined): BudgetPark | undefined => {
  if (park === undefined) return undefined
  return Object.fromEntries(
    Object.entries(park).filter(([key]) => key !== 'answer'),
  ) as unknown as BudgetPark
}
