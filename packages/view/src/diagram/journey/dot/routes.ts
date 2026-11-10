import type { Point } from '../../layout.js'
import type { GraphNode, PlanGraph } from '../../plan-graph.js'
import {
  centreTarget,
  entryOf,
  inside,
  lineInto,
  middleOf,
  nodeAt,
  outletOf,
  outputOf,
  tidy,
  trimmed,
  stepTarget,
  type Route,
  type Target,
} from './places.js'

export interface LegBeat {
  readonly kind: string
  readonly focus: string
}

/** One beat of the dot: the routes it travels, ending where it rests, one per dot. */
export interface Leg {
  readonly routes: readonly Route[]
  readonly travels: boolean
  readonly twinsBefore: boolean
  readonly twinsAfter: boolean
}

export interface LegOptions {
  readonly rest: number
  readonly completed: boolean
}

interface Resting {
  readonly at: Point
  readonly node?: GraphNode | undefined
}

const FALL = 220
const STILL = new Set(['title', 'answer', 'expired', 'raised', 'fallback', 'credits'])

const parentOf = (graph: PlanGraph, node: GraphNode): GraphNode | undefined => {
  const cut = node.path.lastIndexOf('.')
  return cut === -1 ? undefined : nodeAt(graph, node.path.slice(0, cut))
}

const within = (node: GraphNode | undefined, outer: GraphNode): boolean =>
  node !== undefined && (node === outer || inside(node, outer))

const lineFor = (graph: PlanGraph, from: Resting, target: Target): Route => {
  if (within(from.node, target.node)) return []
  const own = lineInto(graph, target.node)
  if (own.length > 0) return own
  const parent = parentOf(graph, target.node)
  return parent === undefined || within(from.node, parent) ? [] : lineInto(graph, parent)
}

interface Ground {
  readonly graph: PlanGraph
  readonly rest: number
}

const routeTo = ({ graph, rest }: Ground, from: Resting, target: Target): Route => {
  const through =
    from.node === undefined || within(target.node, from.node) ? [] : [outletOf(from.node)]
  const route = [from.at, ...through, ...lineFor(graph, from, target), target.end]
  return target.resting ? trimmed(route, rest) : tidy(route)
}

const branchesOf = (graph: PlanGraph, group: GraphNode): readonly GraphNode[] =>
  graph.nodes.filter(({ path }) => {
    const rest = path.slice(group.path.length + 1)
    return path.startsWith(`${group.path}.`) && !rest.includes('.')
  })

/** A twin rests in the group's margin, halfway between its frame and the branch. */
const twinTarget = (group: GraphNode, branch: GraphNode): Target => ({
  node: branch,
  end: { x: (group.x + branch.x) / 2, y: branch.y + branch.height / 2 },
  resting: false,
})

const targetsOf = (graph: PlanGraph, beat: LegBeat, completed: boolean): readonly Target[] => {
  if (STILL.has(beat.kind)) return []
  if (beat.kind === 'finish') {
    const output = outputOf(graph)
    return completed && output !== undefined ? [centreTarget(output)] : []
  }
  const node = nodeAt(graph, beat.focus)
  if (node === undefined) return []
  if (beat.kind === 'surface') return [{ node, end: outletOf(node), resting: false }]
  const branches = beat.kind === 'parallel' ? branchesOf(graph, node) : []
  return branches.length > 0
    ? branches.map((branch) => twinTarget(node, branch))
    : [stepTarget(node)]
}

const routesFor = (
  ground: Ground,
  restings: readonly Resting[],
  targets: readonly Target[],
): readonly Route[] => {
  const [first] = restings
  const [only, ...more] = targets
  if (first === undefined || only === undefined) return []
  if (more.length > 0) return targets.map((to) => routeTo(ground, first, to))
  return restings.map((from) => routeTo(ground, from, only))
}

const entryLeg = (graph: PlanGraph): { leg: Leg; restings: readonly Resting[] } => {
  const entry = entryOf(graph)
  const at = entry === undefined ? { x: 0, y: 0 } : middleOf(entry)
  const leg = { routes: [[{ x: at.x, y: at.y - FALL }, at]], travels: true }
  return { leg: { ...leg, twinsBefore: false, twinsAfter: false }, restings: [{ at, node: entry }] }
}

const stillLeg = (restings: readonly Resting[]): Leg => ({
  routes: restings.map(({ at }) => [at]),
  travels: false,
  twinsBefore: restings.length > 1,
  twinsAfter: restings.length > 1,
})

/** Every beat's leg of the dot, along the drawing's own lines, in order; a poured dot rests nowhere. */
export const dotLegs = (
  graph: PlanGraph,
  beats: readonly LegBeat[],
  options: LegOptions,
): readonly Leg[] => {
  let restings: readonly Resting[] = []
  const legOf = (beat: LegBeat): Leg => {
    if (beat.kind === 'enter') {
      const entered = entryLeg(graph)
      restings = entered.restings
      return entered.leg
    }
    const targets = targetsOf(graph, beat, options.completed)
    const routes = routesFor({ graph, rest: options.rest }, restings, targets)
    if (routes.length === 0) return stillLeg(restings)
    const twinsBefore = restings.length > 1
    restings = targets.map((target, at) => ({
      at: routes[at]?.at(-1) ?? target.end,
      node: target.node,
    }))
    return { routes, travels: true, twinsBefore, twinsAfter: restings.length > 1 }
  }
  return beats.map((beat) => {
    const leg = legOf(beat)
    if (beat.kind === 'finish' && options.completed) restings = []
    return leg
  })
}
