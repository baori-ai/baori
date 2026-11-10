import { refOf, stringOf, type Value } from '../reduce-approval.js'
import type { RunState } from '../run-state.js'
import { moneyWords, personName } from '../story/words.js'

/** A person's word on a run parked at its budget, as the guard recorded it. */
export interface BudgetAnswer {
  readonly by: string
  readonly stopped: boolean
  readonly old?: number
  readonly new?: number
}

/** A run waiting at its run or month budget for a person to raise the limit or stop it. */
export interface BudgetPark {
  readonly path: string
  readonly envelope: string
  readonly field: string
  readonly currency?: string
  readonly spent: number
  readonly limit?: number
  readonly most?: number
  readonly sentence: string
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

/** The run with its budget answer landed, when it was parked at its budget. */
export const answered = (run: RunState, answer: BudgetAnswer | undefined): RunState =>
  run.budget === undefined || answer === undefined
    ? run
    : { ...run, budget: { ...run.budget, answer } }

const amountWords = (park: BudgetPark, amount: number | undefined): string =>
  park.field === 'money'
    ? moneyWords(amount, park.currency)
    : `${moneyWords(amount, undefined)} tokens`

/** Which budget was reached, and what was spent against its limit. */
export const reachedWords = (park: BudgetPark): string => {
  const limit = park.limit === undefined ? '' : ` of its ${amountWords(park, park.limit)} limit`
  return `The ${park.envelope} ${park.field} budget is reached: ${amountWords(park, park.spent)} spent${limit}.`
}

/** What landed after a person raised the limit or stopped the run. */
export const landedWords = (park: BudgetPark, answer: BudgetAnswer): string => {
  const who = personName(answer.by)
  if (answer.stopped) return `${who} stopped the run at its ${park.envelope} budget.`
  return `${who} raised the ${park.envelope} ${park.field} limit from ${amountWords(park, answer.old)} to ${amountWords(park, answer.new)}. The run goes on.`
}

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
