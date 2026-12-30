import type { Event, Plan } from '@baori/contract'

import { refOf, type Value } from '../reduce-approval.js'
import { isLiveOnly } from '../stream/text.js'
import { kindOfStep, parentKind, type Beat, type BeatKind } from './beat-kind.js'

interface Opening {
  readonly kind: BeatKind
  readonly focus: string
}

const CUSTOM_OPENS: Readonly<Record<string, BeatKind>> = {
  'agent.finished': 'surface',
  'approval.answered': 'answer',
  'approval.expired': 'expired',
  'fallback.used': 'fallback',
}

/** Events in seq order; one with no seq, as streamed text, keeps its place just after the event before it. */
export const ordered = (events: readonly Event[]): readonly Event[] => {
  let last = 0
  return events
    .map((event, at) => {
      const key = event.seq ?? (isLiveOnly(event) ? last + 0.5 : at)
      last = event.seq ?? last
      return { event, key, at }
    })
    .sort((one, other) => one.key - other.key || one.at - other.at)
    .map(({ event }) => event)
}

export const customOf = (event: Event, name: string): Value | undefined =>
  event.type === 'CUSTOM' && event.name === name ? event.value : undefined

const stepOpening = (plan: Plan, held: Opening | undefined, event: Event): Opening | undefined => {
  if (event.type !== 'STEP_STARTED') return undefined
  const { path, attempt } = event.step
  if (held?.focus === path || (attempt ?? 1) > 1) return undefined
  if (parentKind(plan, path) === 'parallel') return undefined
  if (held?.kind === 'fallback' && path.startsWith(`${held.focus}.`)) return undefined
  return { kind: kindOfStep(plan, path), focus: path }
}

const budgetKind = (event: Event & { readonly type: 'CUSTOM' }): BeatKind | undefined => {
  if (event.name === 'run.parked') return event.value.reason === 'budget' ? 'budget' : undefined
  if (event.name === 'budget.raised' || event.name === 'budget.finish_allowed') return 'raised'
  return event.name === 'budget.stopped' && typeof event.value.by === 'string'
    ? 'raised'
    : undefined
}

const customKind = (event: Event & { readonly type: 'CUSTOM' }): BeatKind | undefined =>
  CUSTOM_OPENS[event.name] ?? budgetKind(event)

const customOpening = (held: Opening | undefined, event: Event): Opening | undefined => {
  if (event.type !== 'CUSTOM') return undefined
  const kind = customKind(event)
  if (kind === undefined) return undefined
  const path = refOf(event.value)?.path
  const focus = kind === 'answer' ? (held?.focus ?? path) : (path ?? held?.focus)
  return { kind, focus: focus ?? 'all' }
}

const opening = (plan: Plan, held: Opening | undefined, event: Event): Opening | undefined => {
  if (event.type === 'RUN_STARTED') return { kind: 'enter', focus: 'entry' }
  if (event.type === 'RUN_FINISHED') return { kind: 'finish', focus: 'end' }
  const found = stepOpening(plan, held, event) ?? customOpening(held, event)
  return found ?? (held === undefined ? { kind: 'enter', focus: 'entry' } : undefined)
}

const settledKind = (beat: Beat, events: readonly Event[]): BeatKind => {
  if (beat.kind !== 'decision') return beat.kind
  const own = events.slice(beat.from, beat.to)
  const asked = own.some((event) => customOf(event, 'approval.requested') !== undefined)
  const skipped = own.some((event) => customOf(event, 'approval.skipped') !== undefined)
  return asked && !skipped ? 'decision' : 'skipped'
}

/** The beats of a run, over its events ordered by seq: half-open ranges that tile the run. */
export const buildBeats = (plan: Plan, events: readonly Event[]): readonly Beat[] => {
  const sorted = ordered(events)
  const opened: (Opening & { readonly from: number })[] = []
  sorted.forEach((event, at) => {
    const found = opening(plan, opened.at(-1), event)
    if (found !== undefined) opened.push({ ...found, from: at })
  })
  return opened
    .map((open, at) => ({ ...open, to: opened[at + 1]?.from ?? sorted.length }))
    .map((beat) => ({ ...beat, kind: settledKind(beat, sorted) }))
}
