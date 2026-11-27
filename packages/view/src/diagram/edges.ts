import type { RunState } from '../state/run-state.js'
import type { Point } from './layout.js'
import { pointAlong } from './pulse.js'
import { OUTPUT, type GraphEdge } from './plan-graph.js'
import { GAPS } from './sizes.js'

/** draft is the fourth state: a step not yet built and tested. It never reuses the dashed line, which keeps its run meanings. */
export type LineState = 'dashed' | 'solid' | 'flowing' | 'draft'

const stateOfOutput = (run: RunState): LineState => (run.hasOutput ? 'solid' : 'dashed')

const stateOfOwner = (edge: GraphEdge, run: RunState, live: boolean): LineState => {
  const step = run.steps[edge.owner]
  if (step === undefined || step.status === 'skipped') return 'dashed'
  if (edge.write === true && step.write === undefined) return 'dashed'
  if (step.status === 'running' && live) return 'flowing'
  return 'solid'
}

/** Solid once data went this way, flowing only while the run is really moving it. A write counts from write.sent, as the guard may refuse it first. */
export const lineState = (edge: GraphEdge, run: RunState, live: boolean): LineState =>
  edge.owner === OUTPUT ? stateOfOutput(run) : stateOfOwner(edge, run, live)

/** A step that is still draft draws the draft line, whatever the run says; the dashed meanings are left alone. */
export const draftLine = (
  edge: GraphEdge,
  draft: ReadonlySet<string> | undefined,
  state: LineState,
): LineState => (edge.owner !== OUTPUT && draft?.has(edge.owner) === true ? 'draft' : state)

const before = (corner: Point, from: Point, size: number): Point => {
  const span = Math.hypot(from.x - corner.x, from.y - corner.y)
  const part = span === 0 ? 0 : Math.min(size, span / 2) / span
  return { x: corner.x + (from.x - corner.x) * part, y: corner.y + (from.y - corner.y) * part }
}

const round = (value: number): string => String(Math.round(value * 100) / 100)
const at = ({ x, y }: Point): string => `${round(x)} ${round(y)}`

/** The SVG path of a line, with its corners rounded. */
export function linePath(points: readonly Point[]): string {
  const [start, ...rest] = points
  if (start === undefined) return ''
  const steps = rest.map((point, index) => {
    const next = rest[index + 1]
    if (next === undefined) return `L ${at(point)}`
    const previous = points[index] ?? point
    const inn = before(point, previous, GAPS.corner)
    const out = before(point, next, GAPS.corner)
    return `L ${at(inn)} Q ${at(point)} ${at(out)}`
  })
  return [`M ${at(start)}`, ...steps].join(' ')
}

export const lockPoint = (edge: GraphEdge): Point => pointAlong(edge.points, GAPS.lock)
