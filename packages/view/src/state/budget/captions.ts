import type { Event } from '@baori/contract'

import {
  answerOf,
  finishOf,
  landedWords,
  parkOf,
  reachedWords,
  stopAfter,
  type BudgetAnswer,
} from './park.js'
import { customOf } from '../story/beats.js'
import { eventsOf, type CaptionContext, type Template } from '../story/caption-context.js'
import { moneyWords, personName } from '../story/words.js'
import type { Beat } from '../story/beat-kind.js'

/** One budget answer an event holds, read after the answers before it, or nothing when it holds none. */
const answerIn = (event: Event, before: BudgetAnswer | undefined): BudgetAnswer | undefined => {
  const raised = customOf(event, 'budget.raised')
  if (raised !== undefined) return answerOf(raised, false)
  const allowed = customOf(event, 'budget.finish_allowed')
  if (allowed !== undefined) return finishOf(allowed)
  const stopped = customOf(event, 'budget.stopped')
  return stopped === undefined ? undefined : stopAfter(before, answerOf(stopped, true))
}

const parksOnWrite = (event: Event): boolean =>
  customOf(event, 'run.parked')?.reason === 'unknown-write'

const answersFrom = (events: readonly Event[]): readonly (BudgetAnswer | undefined)[] => {
  let last: BudgetAnswer | undefined
  return events.map((event, at) => {
    const found = answerIn(event, last)
    last = found ?? last
    return found?.stopped === true && events.slice(at + 1).some(parksOnWrite)
      ? { ...found, waits: true }
      : found
  })
}

/**
 * The answers a person gave in a beat: each raise, each step let finish, and a stop that names who stopped the run. A
 * stop waits when the run parks on a sent write after it, which the events after the beat say.
 */
export const budgetAnswers = (context: CaptionContext, beat: Beat): readonly BudgetAnswer[] =>
  answersFrom(context.events)
    .slice(beat.from, beat.to)
    .filter((answer) => answer !== undefined)

const parkIn = (context: CaptionContext, beat: Beat) => {
  const value = eventsOf(context, { ...beat, from: 0 })
    .map((event) => customOf(event, 'run.parked'))
    .filter((found) => found?.reason === 'budget')
    .at(-1)
  return parkOf(value ?? {})
}

export const budget: Template = (context, beat) => {
  const park = parkIn(context, beat)
  const left = park.estimate === undefined ? '' : ` ${park.estimate}`
  return `${reachedWords(park)}${left} The run waits for a person to raise the limit, let this step finish or stop it.`
}

export const raised: Template = (context, beat) => {
  const park = parkIn(context, beat)
  return budgetAnswers(context, beat)
    .map((answer) => landedWords(park, answer))
    .join(' ')
}

/** What a budget answer stamps on the ticket and the receipt: what was allowed, and who allowed it. */
export const budgetStamp = (answer: BudgetAnswer, currency: string | undefined): string => {
  const who = personName(answer.by)
  if (answer.finish === 'allowed') return `one step let finish · ${who}`
  if (answer.finish === 'ended') return 'stopped after that step'
  if (answer.waits === true) return `stop asked by ${who}`
  if (answer.stopped) return `stopped by ${who}`
  return `limit raised to ${moneyWords(answer.new, currency)} · ${who}`
}
