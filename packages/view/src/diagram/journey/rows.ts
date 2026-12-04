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
  /** The block's nodes with their places in the graph's node list, so a moved node keeps its place. */
  readonly nodes: readonly (readonly [number, GraphNode])[]
  readonly x: number
  readonly y: number
  readonly width: number
  readonly height: number
}

interface Offset {
  readonly dx: number
  readonly dy: number
}

/** A node set in its row, and where a line leaving it wraps under that row. */
interface PlacedNode {
  readonly node: GraphNode
  readonly turn: number
}

const topOf = (path: string): string => {
  const dot = path.indexOf('.')
  return dot === -1 ? path : path.slice(0, dot)
}

const blockOf = (id: string, nodes: readonly (readonly [number, GraphNode])[]): Block => {
  const x = Math.min(...nodes.map(([, node]) => node.x))
  const y = Math.min(...nodes.map(([, node]) => node.y))
  const width = Math.max(...nodes.map(([, node]) => node.x + node.width)) - x
  const height = Math.max(...nodes.map(([, node]) => node.y + node.height)) - y
  return { id, nodes, x, y, width, height }
}

const blocksOf = (graph: PlanGraph): ReadonlyMap<string, Block> => {
  const grouped = new Map<string, (readonly [number, GraphNode])[]>()
  graph.nodes.forEach((node, at) => {
    const top = topOf(node.path)
    grouped.set(top, [...(grouped.get(top) ?? []), [at, node]])
  })
  return new Map([...grouped].map(([id, nodes]) => [id, blockOf(id, nodes)]))
}

/** The blocks of each row in order; the entry opens the first row and the output closes the last. */
const rowBlocks = (blocks: ReadonlyMap<string, Block>, parts: readonly Part[]): Block[][] => {
  const placed = new Set([ENTRY, OUTPUT])
  const rows = parts.map((part) => {
    const row: Block[] = []
    for (const { path } of part.steps) {
      const block = blocks.get(topOf(path))
      if (block === undefined || placed.has(block.id)) continue
      placed.add(block.id)
      row.push(block)
    }
    return row
  })
  const rest = [...blocks.values()]
    .filter(({ id }) => !placed.has(id))
    .sort((one, other) => one.x - other.x)
  const filled = rows.filter((row) => row.length > 0)
  if (filled.length === 0) filled.push([])
  filled[filled.length - 1]?.push(...rest)
  const entry = blocks.get(ENTRY)
  if (entry !== undefined) filled[0]?.unshift(entry)
  const output = blocks.get(OUTPUT)
  if (output !== undefined) filled[filled.length - 1]?.push(output)
  return filled
}

/** A row's blocks set side by side: each block's move, and each of its nodes moved, by its place in the graph's list. */
interface PlacedRow {
  readonly height: number
  readonly right: number
  readonly offsets: readonly (readonly [string, Offset])[]
  readonly moves: readonly (readonly [number, PlacedNode])[]
}

const placeRow = (row: readonly Block[], y: number): PlacedRow => {
  const height = Math.max(0, ...row.map((block) => block.height))
  const turn = y + height + TURN
  const offsets: (readonly [string, Offset])[] = []
  const moves: (readonly [number, PlacedNode])[] = []
  let x = MARGIN
  for (const block of row) {
    const offset = { dx: x - block.x, dy: y + (height - block.height) / 2 - block.y }
    offsets.push([block.id, offset])
    for (const [at, node] of block.nodes) {
      moves.push([at, { node: { ...node, x: node.x + offset.dx, y: node.y + offset.dy }, turn }])
    }
    x += block.width + ACROSS
  }
  return { height, right: x - ACROSS, offsets, moves }
}

interface Placed {
  readonly nodes: ReadonlyMap<string, PlacedNode>
  readonly offsets: ReadonlyMap<string, Offset>
}

const edgeIn = (edge: GraphEdge, placed: Placed): GraphEdge => {
  const [one, other] = [topOf(edge.from), topOf(edge.to)]
  if (one === other) return { ...edge, points: shifted(edge.points, placed.offsets.get(one)) }
  const from = placed.nodes.get(edge.from)
  const to = placed.nodes.get(edge.to)
  if (from === undefined || to === undefined) return edge
  return {
    ...edge,
    points: linkPoints(from.node, to.node, { turn: from.turn, margin: MARGIN }),
  }
}

/** The story graph placed in rows, one per part; the same nodes and edges, so every reader of a graph reads it. */
export const rowsLayout = (graph: PlanGraph, parts: readonly Part[]): RowsGraph => {
  const offsets = new Map<string, Offset>()
  const placedNodes: PlacedNode[] = graph.nodes.map((node) => ({ node, turn: 0 }))
  const rows: RowBand[] = []
  let y = LABEL
  rowBlocks(blocksOf(graph), parts).forEach((row, at) => {
    const { height, right, offsets: moved, moves } = placeRow(row, y)
    for (const [id, offset] of moved) offsets.set(id, offset)
    for (const [index, one] of moves) placedNodes[index] = one
    rows.push({
      number: at + 1,
      name: parts[at]?.name ?? 'Close',
      x: MARGIN,
      y: y - LABEL,
      width: right - MARGIN,
      height: height + LABEL,
    })
    y += height + DOWN
  })
  const placed: Placed = {
    nodes: new Map(placedNodes.map((one) => [one.node.id, one])),
    offsets,
  }
  const nodes = placedNodes.map(({ node }) => node)
  const edges = graph.edges.map((edge) => edgeIn(edge, placed))
  const width = Math.max(0, ...nodes.map(({ x, width: wide }) => x + wide)) + MARGIN
  const height = Math.max(0, ...nodes.map(({ y: top, height: tall }) => top + tall)) + DOWN
  return { nodes, edges, width, height, rows }
}

/** Whether a graph is drawn in rows. */
export const isRows = (graph: PlanGraph): graph is RowsGraph => 'rows' in graph
