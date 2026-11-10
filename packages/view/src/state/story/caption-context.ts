import type { Event, Plan, Step } from '@baori/contract'

import { stepAt } from '../plan-lookup.js'
import type { Value } from '../reduce-approval.js'
import type { RunState, StepState } from '../run-state.js'
import type { Beat } from './beat-kind.js'
import { customOf } from './beats.js'
import type { SummaryHints } from './summary.js'
import { lowerFirst } from './words.js'

export interface CaptionContext {
  readonly plan: Plan
  readonly events: readonly Event[]
  readonly run: RunState
}

export type Template = (context: CaptionContext, beat: Beat) => string

export const planStep = (context: CaptionContext, path: string): Step | undefined =>
  stepAt(context.plan, path)

export const stepState = (context: CaptionContext, path: string): StepState | undefined =>
  context.run.steps[path]

export const eventsOf = (context: CaptionContext, beat: Beat): readonly Event[] =>
  context.events.slice(beat.from, beat.to)

export const customIn = (context: CaptionContext, beat: Beat, name: string): Value =>
  eventsOf(context, beat)
    .map((event) => customOf(event, name))
    .find((value) => value !== undefined) ?? {}

export const valuesIn = (context: CaptionContext, beat: Beat, name: string): readonly Value[] =>
  eventsOf(context, beat).flatMap((event) => {
    const value = customOf(event, name)
    return value === undefined ? [] : [value]
  })

export const textOf = (value: unknown, key: string): string | undefined => {
  const found = (value as Value | undefined)?.[key]
  return typeof found === 'string' ? found : undefined
}

export const numberOf = (value: unknown, key: string): number | undefined => {
  const found = (value as Value | undefined)?.[key]
  return typeof found === 'number' ? found : undefined
}

export const currencyOf = (run: RunState): string | undefined =>
  Object.values(run.steps)
    .map((step) => textOf(step.output, 'currency'))
    .find((currency) => currency !== undefined)

export const cleanTitle = (title: string): string =>
  title
    .replace(/, \d+ tries, or .*$/, '')
    .replace(/, or use the .*$/, '')
    .replace(/, if you can$/, '')

export const titleAt = (context: CaptionContext, path: string): string =>
  cleanTitle(planStep(context, path)?.title ?? stepState(context, path)?.title ?? path)

export const around = (value: string | undefined, make: (held: string) => string): string =>
  value === undefined ? '' : make(value)

export const okSaid = (step: Step | undefined): string | undefined => {
  const properties = ((step as Value | undefined)?.output as Value | undefined)?.properties as
    Value | undefined
  return textOf(properties?.ok, 'description')
}

const ARRIVES = /\ban? ([a-z]+) (?:is|are|arrives|comes|and|to|for|from|with|that|of|in|on|by)\b/i

export const nounOf = (plan: Plan): string =>
  ARRIVES.exec(plan.manifest?.job ?? '')?.[1]?.toLowerCase() ?? 'request'

export const runNameOf = (plan: Plan): string =>
  plan.title === undefined || plan.title === '' ? 'run' : lowerFirst(plan.title)

export const movesMoney = (plan: Plan): boolean =>
  (plan.manifest?.riskDrivers ?? []).some((driver) => /\bmoney\b/i.test(driver))

export const idWords = (id: string): string =>
  id
    .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
    .replace(/[-_]/g, ' ')
    .toLowerCase()

export const namedRead = (read: string): string => {
  const parts = read.split('.')
  const field = parts.at(-1) ?? read
  const head = parts.length > 1 ? parts.at(-2) : undefined
  return head === undefined || head === 'input' ? field : `${idWords(head)} ${field}`
}

export const nothingMoved = (context: CaptionContext): string =>
  movesMoney(context.plan) ? 'No money moved.' : 'Nothing was changed.'

const countedOf = (step: Step | undefined): string | undefined =>
  /^count (.+)$/i.exec(step?.title ?? '')?.[1]

export const hintsFor = (context: CaptionContext, step: Step | undefined): SummaryHints => {
  const currency = currencyOf(context.run)
  const said = okSaid(step)
  const counted = countedOf(step)
  return {
    ...(currency === undefined ? {} : { currency }),
    ...(said === undefined ? {} : { okSaid: said }),
    ...(counted === undefined ? {} : { counted }),
    ...(step === undefined ? {} : { named: idWords(step.id) }),
  }
}
