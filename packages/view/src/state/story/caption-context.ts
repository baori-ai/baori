import type { Event, Plan, Step } from '@baori/contract'

import { stepAt } from '../plan-lookup.js'
import type { Value } from '../reduce-approval.js'
import type { RunState, StepState } from '../run-state.js'
import type { Beat } from './beat-kind.js'
import { customOf } from './beats.js'
import type { SummaryHints } from './summary.js'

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

const eventsOf = (context: CaptionContext, beat: Beat): readonly Event[] =>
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

export const hintsFor = (context: CaptionContext, step: Step | undefined): SummaryHints => {
  const currency = currencyOf(context.run)
  const said = okSaid(step)
  return {
    ...(currency === undefined ? {} : { currency }),
    ...(said === undefined ? {} : { okSaid: said }),
  }
}
