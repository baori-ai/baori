import type { Step } from '@baori/contract'

import type { Box } from './compose.js'
import type { Point } from './layout.js'
import type { GraphEdge, GraphNode, Known } from './plan-graph.js'
import { GAPS, SIZES } from './sizes.js'

export interface EndRow {
  readonly id: string
  readonly kind: 'tool' | 'channel'
  readonly label: string
  readonly owners: readonly { readonly path: string; readonly visible: string }[]
}

const channelsOf = (step: Step): readonly string[] =>
  step.kind === 'notify' ? Object.keys(step.via) : []

/** Tools and channels in reverse flow order, so a later step's line never crosses an earlier one. */
export const endRows = (known: ReadonlyMap<string, Known>): readonly EndRow[] => {
  const rows = new Map<string, EndRow>()
  const add = (row: Omit<EndRow, 'owners'>, owner: EndRow['owners'][number]): void => {
    const held = rows.get(row.id) ?? { ...row, owners: [] }
    rows.set(row.id, { ...held, owners: [...held.owners, owner] })
  }
  for (const [path, { step, visible }] of [...known.entries()].reverse()) {
    if (step.kind === 'tool') {
      add({ id: `tool:${step.tool}`, kind: 'tool', label: step.tool }, { path, visible })
    }
    for (const channel of channelsOf(step)) {
      add({ id: `channel:${channel}`, kind: 'channel', label: channel }, { path, visible })
    }
  }
  return [...rows.values()]
}

export const endNodes = (
  rows: readonly EndRow[],
  column: { readonly x: number; readonly y: number },
): readonly GraphNode[] =>
  rows.map((row, at) => ({
    id: row.id,
    path: row.id,
    kind: row.kind,
    label: row.label,
    x: column.x,
    y: column.y + at * (SIZES.tool.height + GAPS.row),
    ...SIZES.tool,
  }))

export const fullRight = (box: { readonly x: number; readonly width: number }): number =>
  box.x + box.width

interface Route {
  readonly from: GraphNode
  readonly end: GraphNode
  readonly topLevel: boolean
  readonly gutter: number
}

/** What stands between a nested step and the gutter, on the line out of its middle. */
const inTheWay = ({ from, gutter }: Route, nodes: readonly GraphNode[]): readonly GraphNode[] => {
  const y = from.y + from.height / 2
  return nodes.filter(
    (node) =>
      node.id !== from.id &&
      !from.id.startsWith(`${node.id}.`) &&
      node.x >= fullRight(from) &&
      node.x < gutter &&
      y >= node.y &&
      y <= node.y + node.height,
  )
}

const routeToEnd = (route: Route, nodes: readonly GraphNode[]): Point[] => {
  const { from, end, topLevel, gutter } = route
  const target = { x: end.x, y: end.y + end.height / 2 }
  if (topLevel) {
    const x = from.x + from.width / 2
    return [{ x, y: from.y + from.height }, { x, y: target.y }, target]
  }
  const blocking = inTheWay(route, nodes)
  if (blocking.length > 0) {
    const x = from.x + from.width / 2
    const under = Math.max(...blocking.map((node) => node.y + node.height)) + GAPS.row
    return [
      { x, y: from.y + from.height },
      { x, y: under },
      { x: gutter, y: under },
      { x: gutter, y: target.y },
      target,
    ]
  }
  const y = from.y + from.height / 2
  return [{ x: fullRight(from), y }, { x: gutter, y }, { x: gutter, y: target.y }, target]
}

export interface EndParts {
  readonly chain: Box
  readonly known: ReadonlyMap<string, Known>
  readonly nodes: readonly GraphNode[]
  readonly rows: readonly EndRow[]
  readonly ends: readonly GraphNode[]
}

export const endEdges = ({ chain, known, nodes, rows, ends }: EndParts): readonly GraphEdge[] => {
  const byId = new Map(nodes.map((node) => [node.id, node]))
  const top = new Set(chain.children.map(({ id }) => id))
  const groupRight = (path: string): number =>
    fullRight(chain.children.find((child) => path.startsWith(`${child.id}.`)) ?? chain)
  return rows.flatMap((row, rowAt) =>
    row.owners.flatMap(({ path, visible }) => {
      const from = byId.get(visible)
      const end = ends[rowAt]
      if (from === undefined || end === undefined) return []
      const gutter = groupRight(visible) + (GAPS.rank * (rowAt + 1)) / (rows.length + 1)
      const topLevel = top.has(visible)
      const step = known.get(path)?.step
      return [
        {
          id: `${path}>${row.id}`,
          kind: row.kind === 'tool' ? ('tool' as const) : ('notify' as const),
          from: visible,
          to: row.id,
          owner: path,
          lock: row.kind === 'tool' && step?.kind === 'tool',
          ...(step?.kind === 'tool' && step.access === 'write' ? { write: true } : {}),
          points: routeToEnd({ from, end, topLevel, gutter }, nodes),
        },
      ]
    }),
  )
}
