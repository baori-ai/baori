import { cheerSites, type SiteBeat } from '../../../state/story/personality/cheer-sites.js'
import type { PersonalityBeat, Walk } from '../../../state/story/personality/personality.js'
import type { PlanGraph } from '../../plan-graph.js'
import type { Route } from '../dot/places.js'
import type { Leg } from '../dot/routes.js'
import { isRows, type RowBand } from '../rows.js'
import { gestureOf } from './gestures.js'

export interface WalkInput {
  readonly graph: PlanGraph
  readonly beats: readonly SiteBeat[]
  readonly legs: readonly Leg[]
  /** The kind of the step each beat is at, by the beat's index. */
  readonly steps: readonly (string | undefined)[]
  readonly completed: boolean
}

/** Walks that keep their fixed meaning: falling in at the start, trotting past a step not needed, the last walk. */
const FIXED: ReadonlySet<string> = new Set(['enter', 'skipped', 'finish'])

/** The row whose middle is nearest a height on the drawing. */
const rowAt = (rows: readonly RowBand[], y: number): number => {
  const gaps = rows.map((row) => Math.abs(y - (row.y + row.height / 2)))
  return gaps.indexOf(Math.min(...gaps))
}

/** The one route a beat walks, when it walks one that may carry a quirk. */
const routeOf = (leg: Leg | undefined, beat: SiteBeat): Route | undefined => {
  if (leg === undefined || !leg.travels || leg.routes.length !== 1 || FIXED.has(beat.kind)) {
    return undefined
  }
  return leg.routes.find((route) => route.length >= 2)
}

const walkOf = (input: WalkInput, beat: SiteBeat, at: number): Walk => {
  const route = routeOf(input.legs[at], beat)
  const [from] = route ?? []
  const to = route?.at(-1)
  if (from === undefined || to === undefined) return 'none'
  const { graph } = input
  return isRows(graph) && rowAt(graph.rows, from.y) !== rowAt(graph.rows, to.y)
    ? 'next-row'
    : 'near'
}

/**
 * What the personality may draw at each beat: how far Bao walks, and whether a small success happens where his
 * gesture is a plain rest, so a cheer never covers a gesture that means something.
 */
export const personalityBeats = (input: WalkInput): readonly PersonalityBeat[] => {
  const sites = cheerSites(input.beats, input.completed)
  return input.beats.map((beat, at) => {
    const gesture = gestureOf({
      kind: beat.kind,
      step: input.steps[at],
      completed: input.completed,
    })
    return { walk: walkOf(input, beat, at), cheers: sites[at] === true && gesture === 'rest' }
  })
}
