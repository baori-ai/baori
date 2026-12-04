import type { RunState } from '../../state/run-state.js'
import { ENTRY, OUTPUT, type GraphNode, type PlanGraph } from '../plan-graph.js'
import { nodeOfPath } from '../stage/frame.js'
import type { RowBand } from './rows.js'

export interface Spot {
  readonly kind: string
  readonly focus: string
}

export interface Rect {
  readonly x: number
  readonly y: number
  readonly width: number
  readonly height: number
}

export interface Spotlit {
  readonly ids: ReadonlySet<string>
  readonly rect?: Rect
}

const WHOLE: Spotlit = { ids: new Set() }
const FAILING = new Set(['stopped', 'failed'])
const SUB_AGENT = new Set(['dive', 'inner', 'surface'])

const isTop = ({ path, kind }: GraphNode): boolean =>
  !path.includes('.') && kind !== 'tool' && kind !== 'channel'

/** Two places on different rows differ in their middles by more than this; on one row they share it. */
const SAME_ROW = 1

const middleY = ({ y, height }: GraphNode): number => y + height / 2

/** Reading order: by row, then left to right, so a drawing in rows reads as the plan does. */
const reading = (one: GraphNode, other: GraphNode): number =>
  Math.abs(middleY(one) - middleY(other)) > SAME_ROW
    ? middleY(one) - middleY(other)
    : one.x - other.x

const tops = (graph: PlanGraph): readonly GraphNode[] =>
  graph.nodes.filter((node) => isTop(node) && node.id !== ENTRY && node.id !== OUTPUT).sort(reading)

const within = (graph: PlanGraph, path: string): readonly GraphNode[] =>
  graph.nodes.filter((node) => node.path === path || node.path.startsWith(`${path}.`))

const byId = (graph: PlanGraph, ids: readonly string[]): readonly GraphNode[] =>
  graph.nodes.filter(({ id }) => ids.includes(id))

const stoppedAt = (graph: PlanGraph, run: RunState): GraphNode | undefined => {
  const path = run.stoppedBy ?? run.order.find((at) => FAILING.has(run.steps[at]?.status ?? ''))
  return nodeOfPath(graph.nodes, path)
}

const finishNodes = (graph: PlanGraph, run: RunState): readonly GraphNode[] => {
  const stopped = stoppedAt(graph, run)
  if (stopped !== undefined) return [stopped]
  return [...tops(graph).slice(-2), ...byId(graph, [OUTPUT])]
}

const spotNodes = (graph: PlanGraph, spot: Spot, run: RunState): readonly GraphNode[] => {
  if (spot.kind === 'enter') return [...byId(graph, [ENTRY]), ...tops(graph).slice(0, 1)]
  if (spot.kind === 'finish') return finishNodes(graph, run)
  if (spot.kind === 'parallel') return within(graph, spot.focus)
  if (SUB_AGENT.has(spot.kind)) return within(graph, spot.focus.split('.')[0] ?? spot.focus)
  const node = nodeOfPath(graph.nodes, spot.focus)
  return node === undefined ? [] : [node]
}

/** The smallest rectangle around every node given. */
export const around = (nodes: readonly GraphNode[]): Rect | undefined => {
  if (nodes.length === 0) return undefined
  const left = Math.min(...nodes.map(({ x }) => x))
  const top = Math.min(...nodes.map(({ y }) => y))
  const right = Math.max(...nodes.map(({ x, width }) => x + width))
  const bottom = Math.max(...nodes.map(({ y, height }) => y + height))
  return { x: left, y: top, width: right - left, height: bottom - top }
}

/** What the camera frames for a beat: the nodes in the spotlight and the rectangle around them. */
export const spotOf = (graph: PlanGraph, spot: Spot, run: RunState): Spotlit => {
  if (spot.focus === 'all') return WHOLE
  const nodes = spotNodes(graph, spot, run)
  const rect = around(nodes)
  if (rect === undefined) return WHOLE
  return { ids: new Set(nodes.map(({ id }) => id)), rect }
}

export interface Journey {
  readonly spotlit: Spotlit
  readonly next?: string | undefined
  /** How the story ends at its finish: the well filled, or stopped empty. */
  readonly ending?: 'filled' | 'stopped' | undefined
  /** Each numbered step's number by path, from the plan's parts. */
  readonly numbers?: ReadonlyMap<string, number> | undefined
  /** The rows the story is drawn in, one per part, each with its name. */
  readonly rows?: readonly RowBand[] | undefined
}

/** A node's place in the spotlight: in it, around it (a frame holding it), or dimmed. */
export const spotClass = (id: string, spotlit: Spotlit): string => {
  if (spotlit.rect === undefined) return ''
  if (spotlit.ids.has(id)) return 'is-spot'
  return [...spotlit.ids].some((inner) => inner.startsWith(`${id}.`)) ? 'is-around' : 'is-dim'
}
