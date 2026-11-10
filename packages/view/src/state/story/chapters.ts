import type { Plan } from '@baori/contract'

import { stepAt } from '../plan-lookup.js'
import type { Beat, BeatKind } from './beat-kind.js'

const chapters = ['Understand', 'Gather', 'Check', 'Decide', 'Act', 'Tell'] as const

type Flow = (typeof chapters)[number]
export type Chapter = Flow | 'Title' | 'Result' | 'Credits'

const FIXED: Readonly<Partial<Record<BeatKind, Chapter>>> = {
  title: 'Title',
  finish: 'Result',
  credits: 'Credits',
}

const BY_KIND: Readonly<Partial<Record<BeatKind, Flow>>> = {
  enter: 'Understand',
  parallel: 'Gather',
  dive: 'Check',
  inner: 'Check',
  surface: 'Check',
  decision: 'Decide',
  answer: 'Decide',
  expired: 'Decide',
  skipped: 'Decide',
  budget: 'Decide',
  raised: 'Decide',
  wait: 'Act',
  write: 'Act',
  fallback: 'Act',
  notify: 'Tell',
}

const BY_STEP: Readonly<Record<string, Flow>> = { tool: 'Gather', code: 'Check' }

const order = (chapter: Flow): number => chapters.indexOf(chapter)

const proposed = (plan: Plan, beat: Beat, held: Flow): Flow | undefined => {
  if (beat.kind !== 'step') return BY_KIND[beat.kind]
  const kind = stepAt(plan, beat.focus)?.kind ?? ''
  if (kind !== 'ai') return BY_STEP[kind]
  return order(held) >= order('Decide') ? 'Tell' : 'Understand'
}

/** One chapter per beat: a gate keeps the chapter before it, and the story never goes back. The frames and the finish have their own. */
export const withChapters = <B extends Beat>(
  plan: Plan,
  beats: readonly B[],
): readonly (B & { readonly chapter: Chapter })[] => {
  let held: Flow = 'Understand'
  return beats.map((beat) => {
    const fixed = FIXED[beat.kind]
    if (fixed !== undefined) return { ...beat, chapter: fixed }
    const next = proposed(plan, beat, held)
    if (next !== undefined && order(next) >= order(held)) held = next
    return { ...beat, chapter: held }
  })
}

export const chapterOf = (plan: Plan, beats: readonly Beat[]): readonly Chapter[] =>
  withChapters(plan, beats).map(({ chapter }) => chapter)
