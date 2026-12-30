import type { Value } from '../reduce-approval.js'
import { moneyWords } from '../story/words.js'

const UNKNOWN: Readonly<Record<string, string>> = {
  'no-total': 'What the rest costs is unknown: nobody has said how many items are left.',
  'nothing-finished': 'What the rest costs is unknown: no item has finished yet.',
  'no-cost': 'What the rest costs is unknown: the cost of the work so far is not known.',
}
const NOT_SAID = 'What the rest costs is unknown.'

const items = (count: unknown): string => `${String(count)} item${count === 1 ? '' : 's'}`

const asValue = (value: unknown): Value | undefined =>
  typeof value === 'object' && value !== null ? (value as Value) : undefined

const amountOf = (estimate: Value): string | undefined => {
  const money = asValue(asValue(estimate.cost)?.money)
  return typeof money?.amount === 'number'
    ? moneyWords(money.amount, money.currency as string | undefined)
    : undefined
}

/** What the guard said the work left would cost, in one sentence, or why nobody knows. It works nothing out itself. */
export const estimateWords = (value: Value): string | undefined => {
  if (value.estimate === undefined) return undefined
  const estimate = asValue(value.estimate)
  const amount = estimate === undefined ? undefined : amountOf(estimate)
  if (estimate === undefined || amount === undefined)
    return UNKNOWN[String(value.estimateUnknown)] ?? NOT_SAID
  return estimate.itemsLeft === undefined
    ? `The step that did not fit could cost up to ${amount}.`
    : `About ${amount} more for the ${items(estimate.itemsLeft)} left, going by the ${items(estimate.itemsFinished)} finished.`
}
