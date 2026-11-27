import { draftLine, lineState, type LineState } from '../edges.js'
import { fullRight } from '../end-column.js'
import type { Point } from '../layout.js'
import {
  OUTPUT,
  type GraphEdge,
  type GraphNode,
  type GraphStub,
  type PlanGraph,
} from '../plan-graph.js'
import { GAPS, SIZES } from '../sizes.js'

interface Hung {
  readonly anchor: GraphNode
  readonly top: GraphNode
  readonly lines: readonly GraphEdge[]
}

const isEnd = ({ kind }: GraphNode): boolean => kind === 'tool' || kind === 'channel'
const isStanding = (node: GraphNode): boolean => !isEnd(node) && node.kind !== 'output'
const bottom = ({ y, height }: { readonly y: number; readonly height: number }): number =>
  y + height

/** A step's own node and every group around it, outermost first. */
const lineageOf = (nodes: readonly GraphNode[], path: string): readonly GraphNode[] =>
  nodes
    .filter(({ id }) => path === id || path.startsWith(`${id}.`))
    .sort((a, b) => a.id.length - b.id.length)

/** Lanes stack with nothing between them, so a stub hangs under the whole parallel block. */
const hungLines = (nodes: readonly GraphNode[], edges: readonly GraphEdge[]): readonly Hung[] => {
  const hung = new Map<string, Hung>()
  for (const edge of edges.filter(({ kind }) => kind !== 'flow')) {
    const lineage = lineageOf(nodes, edge.from)
    const [top] = lineage
    const own = lineage.at(-1)
    if (top === undefined || own === undefined) continue
    const anchor = lineage.find(({ step }) => step?.kind === 'parallel') ?? own
    const key = `${anchor.id}>${edge.to}`
    hung.set(key, { anchor, top, lines: [...(hung.get(key)?.lines ?? []), edge] })
  }
  return [...hung.values()]
}

const stubAt = ({ anchor, top, lines }: Hung, row: number, edge: GraphEdge): GraphStub => {
  const y = bottom(top) + GAPS.stubDrop + row * (SIZES.tool.height + GAPS.row)
  const x = anchor.x + GAPS.stubIn
  const middle = y + SIZES.tool.height / 2
  const end: Point = { x: x + GAPS.stubRun, y: middle }
  return {
    id: edge.id,
    kind: edge.kind,
    from: anchor.id,
    label: edge.to.slice(edge.to.indexOf(':') + 1),
    word: edge.kind === 'tool' ? 'tool' : 'channel',
    lock: edge.lock,
    lines,
    points: [{ x, y: bottom(anchor) }, { x, y: middle }, end],
    end,
    words: { ...SIZES.tool, x: end.x + GAPS.stubRun, y },
  }
}

/** Rows run right to left down the step's column, so a line further left never crosses a name, and a step's own tools read in flow order. */
const stubsOf = (
  nodes: readonly GraphNode[],
  edges: readonly GraphEdge[],
): readonly GraphStub[] => {
  const taken = new Map<string, number>()
  return [...hungLines(nodes, edges)]
    .reverse()
    .sort((a, b) => b.anchor.x - a.anchor.x)
    .flatMap((hung) => {
      const [edge] = hung.lines
      if (edge === undefined) return []
      const row = taken.get(hung.top.id) ?? 0
      taken.set(hung.top.id, row + 1)
      return [stubAt(hung, row, edge)]
    })
}

/** The drawing with the panel open: each tool in a stub under its step, and no line to the right edge. */
export const stagedGraph = (graph: PlanGraph): PlanGraph => {
  const standing = graph.nodes.filter(isStanding)
  const stubs = stubsOf(standing, graph.edges)
  const x = Math.max(...standing.map(fullRight)) + GAPS.rank
  const nodes = graph.nodes
    .filter((node) => !isEnd(node))
    .map((node) => (node.kind === 'output' ? { ...node, x } : node))
  const edges = graph.edges
    .filter(({ kind }) => kind === 'flow')
    .map((edge) =>
      edge.to === OUTPUT
        ? {
            ...edge,
            points: edge.points.map((point, at) => (at === 0 ? point : { x, y: point.y })),
          }
        : edge,
    )
  const words = stubs.map(({ words: box }) => box)
  return {
    nodes,
    edges,
    stubs,
    width: Math.max(...nodes.map(fullRight), ...words.map(fullRight)),
    height: Math.max(...nodes.map(bottom), ...words.map(bottom)),
  }
}

/** A stub stands for every step it gathers, so it reads as far along as the furthest of them. */
export const stubLine = (
  { lines }: GraphStub,
  run: Parameters<typeof lineState>[1],
  live: boolean,
): LineState => {
  const states = lines.map((line) => lineState(line, run, live))
  return (['flowing', 'solid'] as const).find((state) => states.includes(state)) ?? 'dashed'
}

/** A stub is draft when every step it gathers is still draft. */
export const stubDraft = (
  { lines }: GraphStub,
  draft: ReadonlySet<string> | undefined,
  state: LineState,
): LineState =>
  lines.length > 0 && lines.every((line) => draftLine(line, draft, state) === 'draft')
    ? 'draft'
    : state
