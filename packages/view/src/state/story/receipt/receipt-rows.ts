import type { Event } from '@baori/contract'

import { customOf } from '../beats.js'
import { textOf } from '../caption-context.js'
import { cutNear, moneyWords, quoted, realDuration } from '../words.js'

type Value = Readonly<Record<string, unknown>>

interface Asked {
  readonly at: number
  readonly ended?: number
}

const askedTimes = (events: readonly Event[]): ReadonlyMap<string, Asked> => {
  const asked = new Map<string, Asked>()
  for (const event of events) {
    const requested = textOf(customOf(event, 'approval.requested'), 'approvalId')
    if (requested !== undefined) asked.set(requested, { at: event.timestamp })
    const closing = customOf(event, 'approval.answered') ?? customOf(event, 'approval.expired')
    const ended = textOf(closing, 'approvalId')
    const held = ended === undefined ? undefined : asked.get(ended)
    if (ended !== undefined && held !== undefined)
      asked.set(ended, { ...held, ended: event.timestamp })
  }
  return asked
}

/** How long a person was asked and not yet answered, summed over every approval asked. */
export const waitedFor = (events: readonly Event[]): number | undefined => {
  const asked = [...askedTimes(events).values()]
  if (asked.length === 0) return undefined
  const end = events.at(-1)?.timestamp ?? 0
  return asked.reduce((sum, { at, ended }) => sum + (ended ?? end) - at, 0)
}

const moneyOf = (value: unknown): string | undefined => {
  const money = (value as Value | undefined)?.money as Value | undefined
  const amount = money?.amount
  return typeof amount === 'number' ? moneyWords(amount, textOf(money, 'currency')) : undefined
}

/** The run's cost, against the plan's run budget when it has one. */
export const costWords = (cost: unknown, budget: unknown): string => {
  const spent = moneyOf(cost)
  if (spent === undefined) return 'No cost recorded'
  const limit = moneyOf((budget as Value | undefined)?.run)
  return limit === undefined ? spent : `${spent} of a ${limit} budget`
}

/** The real time, with the share a person spent deciding. */
export const timeWords = (duration: number | undefined, waited: number | undefined): string => {
  const real = realDuration(duration)
  return waited === undefined
    ? real
    : `${real}, of which ${realDuration(waited)} waiting for a person`
}

/** Who was told: each notify step's address and quoted preview. */
export const toldWords = (events: readonly Event[]): readonly string[] =>
  events.flatMap((event) => {
    const sent = customOf(event, 'notify.sent')
    const kind = textOf((sent as Value | undefined)?.step, 'kind')
    if (sent === undefined || kind !== 'notify') return []
    const to = textOf(sent, 'to') ?? textOf(sent, 'channel') ?? 'the channel'
    const preview = textOf(sent, 'preview')
    return [preview === undefined ? to : `${to}: ${quoted(cutNear(preview, 90))}`]
  })

/** Each eval the run was scored on: its name, its score and the threshold it passes at. */
export const evalWords = (events: readonly Event[]): readonly string[] =>
  events.flatMap((event) => {
    const scored = customOf(event, 'eval.scored') as Value | undefined
    const name = textOf(scored, 'name')
    const { score, threshold } = scored ?? {}
    if (name === undefined || typeof score !== 'number' || typeof threshold !== 'number') return []
    const verdict = score >= threshold ? 'passes' : 'below'
    return [`${name} ${String(score)}, ${verdict} its threshold of ${String(threshold)}`]
  })
