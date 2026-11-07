import type { Plan } from '@baori/contract'

import { absolute, composeShape, type Box } from './compose.js'
import { endEdges, endNodes, endRows, fullRight, type EndRow } from './end-column.js'
import { GAPS, SIZES } from './sizes.js'
import {
  allBoxes,
  ENTRY,
  innerEdges,
  OUTPUT,
  padded,
  place,
  shapeOf,
  walkKnown,
  type GraphEdge,
  type GraphNode,
  type Known,
  type PlanGraph,
} from './plan-graph.js'

const composedChain = (
  plan: Plan,
  expanded: ReadonlySet<string>,
  known: ReadonlyMap<string, Known>,
): Box => {
  const steps = plan.steps.map((step) => shapeOf(step, '', expanded))
  const entry = { kind: 'leaf', id: ENTRY, ...SIZES.entry } as const
  return absolute(
    padded(composeShape({ kind: 'chain', id: 'chain', children: [entry, ...steps] }), known),
  )
}

const lastChild = (chain: Box): Box => chain.children.reduce<Box>((_, child) => child, chain)

const outputOf = (chain: Box, x: number): { node: GraphNode; edge: GraphEdge } => {
  const last = lastChild(chain)
  const y = last.y + last.height / 2
  return {
    node: {
      id: OUTPUT,
      path: OUTPUT,
      kind: 'output',
      label: 'output',
      x,
      y: y - SIZES.output.height / 2,
      ...SIZES.output,
    },
    edge: {
      id: `${last.id}>${OUTPUT}`,
      kind: 'flow',
      from: last.id,
      to: OUTPUT,
      owner: OUTPUT,
      lock: false,
      points: [
        { x: fullRight(last), y },
        { x, y },
      ],
    },
  }
}

/** The first row sits just under whatever stands to the right of the first step that owns a line. */
const columnTop = (chain: Box, rows: readonly EndRow[]): number => {
  const owners = new Set(rows.flatMap(({ owners: held }) => held.map(({ visible }) => visible)))
  const first = chain.children.findIndex(
    ({ id }) => owners.has(id) || [...owners].some((path) => path.startsWith(`${id}.`)),
  )
  const standing = chain.children.slice(first + 1)
  return Math.max(...standing.map((box) => box.y + box.height), 0) + GAPS.column
}

/** Our own pass: the chain from dagre, then the right edge column under it, then the output past it. */
export function planGraph(plan: Plan, expanded: ReadonlySet<string> = new Set()): PlanGraph {
  const seen = new Map<string, Known>()
  walkKnown(plan.steps, { expanded, seen })
  const chain = composedChain(plan, expanded, seen)
  const boxes = allBoxes(chain).filter((box) => box !== chain)
  const nodes = boxes.map((box): GraphNode => {
    const node = place(box, seen)
    return box.id === ENTRY ? { ...node, kind: 'entry', label: plan.title ?? plan.agent } : node
  })
  const rows = endRows(seen)
  const column = { x: chain.width + GAPS.column, y: columnTop(chain, rows) }
  const ends = endNodes(rows, column)
  const output = outputOf(chain, column.x + SIZES.tool.width + GAPS.column)
  return {
    nodes: [...nodes, ...ends, output.node],
    edges: [
      ...boxes.flatMap(innerEdges),
      ...innerEdges(chain),
      output.edge,
      ...endEdges({ chain, known: seen, nodes, rows, ends }),
    ],
    width: fullRight(output.node),
    height: Math.max(chain.height, column.y + rows.length * (SIZES.tool.height + GAPS.row)),
  }
}
