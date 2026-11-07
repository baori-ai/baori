import type { Point } from '../../layout.js'
import { ENTRY, OUTPUT, type GraphNode, type PlanGraph } from '../../plan-graph.js'
import { nodeOfPath } from '../../stage/frame.js'

export type Route = readonly Point[]

/** Where the dot ends a route: before a step's inlet, or in the middle of the entry or output. */
export interface Target {
  readonly node: GraphNode
  readonly end: Point
  readonly resting: boolean
}

export const inletOf = ({ x, y, height }: GraphNode): Point => ({ x, y: y + height / 2 })

export const outletOf = ({ x, y, width, height }: GraphNode): Point => ({
  x: x + width,
  y: y + height / 2,
})

export const middleOf = ({ x, y, width, height }: GraphNode): Point => ({
  x: x + width / 2,
  y: y + height / 2,
})

export const nodeAt = (graph: PlanGraph, path: string): GraphNode | undefined =>
  nodeOfPath(graph.nodes, path)

export const lineInto = (graph: PlanGraph, node: GraphNode): Route =>
  graph.edges.find(({ to }) => to === node.id)?.points ?? []

export const inside = (inner: GraphNode, outer: GraphNode): boolean =>
  inner.path.startsWith(`${outer.path}.`)

export const stepTarget = (node: GraphNode): Target => ({
  node,
  end: inletOf(node),
  resting: true,
})

export const centreTarget = (node: GraphNode): Target => ({
  node,
  end: middleOf(node),
  resting: false,
})

export const entryOf = (graph: PlanGraph): GraphNode | undefined => nodeAt(graph, ENTRY)

export const outputOf = (graph: PlanGraph): GraphNode | undefined => nodeAt(graph, OUTPUT)

const same = (one: Point, other: Point): boolean => one.x === other.x && one.y === other.y

/** A route without points that repeat the one before them. */
export const tidy = (route: Route): Route =>
  route.filter((point, at) => at === 0 || !same(point, route[at - 1] ?? point))

/** The route cut short by a distance, back along its own segments from its end. */
export const trimmed = (route: Route, distance: number): Route => {
  const [last, before, ...rest] = [...tidy(route)].reverse()
  if (last === undefined || before === undefined) return tidy(route)
  const length = Math.hypot(last.x - before.x, last.y - before.y)
  if (distance >= length && rest.length > 0) {
    return trimmed([...rest].reverse().concat(before), distance - length)
  }
  const back = Math.min(distance, length) / length
  const end = { x: last.x - (last.x - before.x) * back, y: last.y - (last.y - before.y) * back }
  return [...rest].reverse().concat(before, end)
}
