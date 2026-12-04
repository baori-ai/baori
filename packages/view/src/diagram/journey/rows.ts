import type { Part, PartName } from '../../state/parts/plan-parts.js'
import { ENTRY, OUTPUT, type GraphEdge, type GraphNode, type PlanGraph } from '../plan-graph.js'
import { GAPS, GRID } from '../sizes.js'
import { linkPoints, shifted } from './rows-lines.js'

/**
 * The story's drawing in rows: one row per part of the plan, read left to right then down. Each top-level place
 * (a step, a Both at once box or a small agent with its inside) moves as one block, so the graph keeps its shape:
 * the same nodes, the same edges by id, only placed in rows, and the places, routes, spot and camera read it as before.
 */

/** One row's band: the part it shows and the room it takes, its name above it. */
export interface RowBand {
  readonly number: number
  readonly name: PartName
  readonly x: number
  readonly y: number
  readonly width: number
  readonly height: number
}

export interface RowsGraph extends PlanGraph {
  readonly rows: readonly RowBand[]
}

/** Room between two places in a row, for the arrow that gives their order. */
const ACROSS = GAPS.rank * 2

/** Room under a row, for its rule words and the line that wraps to the next row. */
const DOWN = GRID * 2

/** Room above a row for its part's name. */
const LABEL = GRID / 2

const MARGIN = ACROSS / 2

/** Where a wrapping line turns, under the rule words and above the next row's name. */
const TURN = GRID

interface Block {
  readonly id: string
  readonly nodes: readonly GraphNode[]
  readonly x: number
  readonly y: number
  readonly width: number
  readonly height: number
}

interface Offset {
  readonly dx: number
  readonly dy: number
  readonly row: number
}

const topOf = (path: string): string => path.split('.')[0] ?? path

const blockOf = (id: string, nodes: readonly GraphNode[]): Block => {
  const x = Math.min(...nodes.map((node) => node.x))
  const y = Math.min(...nodes.map((node) => node.y))
  const width = Math.max(...nodes.map((node) => node.x + node.width)) - x
  const height = Math.max(...nodes.map((node) => node.y + node.height)) - y
  return { id, nodes, x, y, width, height }
}

const blocksOf = (graph: PlanGraph): ReadonlyMap<string, Block> => {
  const grouped = new Map<string, GraphNode[]>()
  for (const node of graph.nodes) {
    const top = topOf(node.path)
    grouped.set(top, [...(grouped.get(top) ?? []), node])
  }
  return new Map([...grouped].map(([id, nodes]) => [id, blockOf(id, nodes)]))
}

/** The blocks of each row in order; the entry opens the first row and the output closes the last. */
const rowIds = (blocks: ReadonlyMap<string, Block>, parts: readonly Part[]): string[][] => {
  const placed = new Set([ENTRY, OUTPUT])
  const rows = parts.map((part) => {
    const ids: string[] = []
    for (const { path } of part.steps) {
      const id = topOf(path)
      if (!blocks.has(id) || placed.has(id)) continue
      placed.add(id)
      ids.push(id)
    }
    return ids
  })
  const rest = [...blocks.values()]
    .filter(({ id }) => !placed.has(id))
    .sort((one, other) => one.x - other.x)
    .map(({ id }) => id)
  const filled = [...rows.filter((row) => row.length > 0)]
  if (filled.length === 0) filled.push([])
  filled[filled.length - 1]?.push(...rest)
  if (blocks.has(ENTRY)) filled[0]?.unshift(ENTRY)
  if (blocks.has(OUTPUT)) filled[filled.length - 1]?.push(OUTPUT)
  return filled
}

interface Placing {
  readonly blocks: ReadonlyMap<string, Block>
  readonly offsets: Map<string, Offset>
  readonly bands: RowBand[]
}

const placeRow = (
  ids: readonly string[],
  at: { readonly y: number; readonly row: number },
  placing: Placing,
): { readonly height: number; readonly right: number } => {
  const row = ids.flatMap((id) => placing.blocks.get(id) ?? [])
  const height = Math.max(0, ...row.map((block) => block.height))
  let x = MARGIN
  for (const block of row) {
    placing.offsets.set(block.id, {
      dx: x - block.x,
      dy: at.y + (height - block.height) / 2 - block.y,
      row: at.row,
    })
    x += block.width + ACROSS
  }
  return { height, right: x - ACROSS }
}

const moved = (node: GraphNode, offset: Offset | undefined): GraphNode =>
  offset === undefined ? node : { ...node, x: node.x + offset.dx, y: node.y + offset.dy }

interface Placed {
  readonly nodes: ReadonlyMap<string, GraphNode>
  readonly offsets: ReadonlyMap<string, Offset>
  readonly bands: readonly RowBand[]
}

const edgeIn = (edge: GraphEdge, placed: Placed): GraphEdge => {
  const [one, other] = [topOf(edge.from), topOf(edge.to)]
  if (one === other) return { ...edge, points: shifted(edge.points, placed.offsets.get(one)) }
  const from = placed.nodes.get(edge.from)
  const to = placed.nodes.get(edge.to)
  if (from === undefined || to === undefined) return edge
  const band = placed.bands[placed.offsets.get(one)?.row ?? 0]
  const turn = band === undefined ? from.y + from.height + TURN : band.y + band.height + TURN
  return { ...edge, points: linkPoints(from, to, { turn, margin: MARGIN }) }
}

const placeAll = (graph: PlanGraph, parts: readonly Part[]): Placed => {
  const blocks = blocksOf(graph)
  const placing: Placing = { blocks, offsets: new Map(), bands: [] }
  let y = LABEL
  rowIds(blocks, parts).forEach((ids, row) => {
    const { height, right } = placeRow(ids, { y, row }, placing)
    placing.bands.push({
      number: row + 1,
      name: parts[row]?.name ?? 'Close',
      x: MARGIN,
      y: y - LABEL,
      width: right - MARGIN,
      height: height + LABEL,
    })
    y += height + DOWN
  })
  const nodes = new Map(
    graph.nodes.map((node) => [node.id, moved(node, placing.offsets.get(topOf(node.path)))]),
  )
  return { nodes, offsets: placing.offsets, bands: placing.bands }
}

/** The story graph placed in rows, one per part; the same nodes and edges, so every reader of a graph reads it. */
export const rowsLayout = (graph: PlanGraph, parts: readonly Part[]): RowsGraph => {
  const placed = placeAll(graph, parts)
  const nodes = graph.nodes.map((node) => placed.nodes.get(node.id) ?? node)
  const edges = graph.edges.map((edge) => edgeIn(edge, placed))
  const width = Math.max(0, ...nodes.map(({ x, width: wide }) => x + wide)) + MARGIN
  const height = Math.max(0, ...nodes.map(({ y, height: tall }) => y + tall)) + DOWN
  return { nodes, edges, width, height, rows: placed.bands }
}

/** Whether a graph is drawn in rows. */
export const isRows = (graph: PlanGraph): graph is RowsGraph => 'rows' in graph
