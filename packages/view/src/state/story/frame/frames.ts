import type { Event, Plan } from '@baori/contract'

import type { Beat } from '../beat-kind.js'
import { personName } from '../words.js'
import { designedIn, filled, planTitle, teamOf } from './frame-captions.js'

const ENDS = new Set(['RUN_FINISHED', 'RUN_ERROR'])

/** The story's frame: a title first, always, and credits last once the run has ended. */
export const framed = (beats: readonly Beat[], events: readonly Event[]): readonly Beat[] => {
  const title: Beat = { kind: 'title', focus: 'all', from: 0, to: 0 }
  const ended = events.some(({ type }) => ENDS.has(type))
  const end = events.length
  const credits: Beat = { kind: 'credits', focus: 'all', from: end, to: end }
  return ended ? [title, ...beats, credits] : [title, ...beats]
}

/** What the title and credits cards show, all of it read from the plan. */
export interface Frame {
  readonly title: string
  readonly job: string | undefined
  readonly team: string | undefined
  readonly owner: string | undefined
  readonly success: readonly string[]
  readonly never: readonly string[]
  readonly risk: string | undefined
  readonly riskDrivers: readonly string[]
  readonly designed: readonly string[]
}

const ownerOf = (plan: Plan): string | undefined => {
  const person = plan.manifest?.owner?.person
  return person === undefined ? undefined : personName(person)
}

/** The cards' words: the plan's title, its promise and what its builders designed in. */
export const frameOf = (plan: Plan): Frame => {
  const { job, success = [], never = [], riskDrivers = [] } = plan.manifest ?? { job: '' }
  return {
    title: planTitle(plan),
    job: filled(job),
    team: teamOf(plan),
    owner: ownerOf(plan),
    success,
    never,
    risk: plan.risk,
    riskDrivers,
    designed: designedIn(plan),
  }
}
