import { layoutGraph, type RoutedEdge } from './layout.js'
import { GAPS } from './sizes.js'

export interface LeafShape {
  readonly kind: 'leaf'
  readonly id: string
  readonly width: number
  readonly height: number
}

export interface GroupShape {
  readonly kind: 'lanes' | 'chain'
  readonly id: string
  readonly children: readonly Shape[]
}

export type Shape = LeafShape | GroupShape

export interface Box {
  readonly id: string
  readonly x: number
  readonly y: number
  readonly width: number
  readonly height: number
  readonly children: readonly Box[]
  readonly edges: readonly RoutedEdge[]
}

const chainEdges = (ids: readonly string[]): { from: string; to: string }[] =>
  ids.slice(1).map((to, at) => ({ from: ids[at] ?? '', to }))

const GROUP_GAPS = {
  lanes: { rankGap: 0, nodeGap: GAPS.lane },
  chain: { rankGap: GAPS.rank, nodeGap: GAPS.node },
} as const

/** Lays the inner subgraph out first, then hands the whole group back as one sized box. */
export function composeShape(shape: Shape): Box {
  if (shape.kind === 'leaf') {
    const { id, width, height } = shape
    return { id, x: 0, y: 0, width, height, children: [], edges: [] }
  }
  const inner = shape.children.map(composeShape)
  const ids = inner.map(({ id }) => id)
  const laid = layoutGraph({
    nodes: inner.map(({ id, width, height }) => ({ id, width, height })),
    edges: shape.kind === 'chain' ? chainEdges(ids) : [],
    ...GROUP_GAPS[shape.kind],
  })
  const children = inner.map((box, at) => ({
    ...box,
    x: laid.nodes[at]?.x ?? 0,
    y: laid.nodes[at]?.y ?? 0,
  }))
  return {
    id: shape.id,
    x: 0,
    y: 0,
    width: laid.width,
    height: laid.height,
    children,
    edges: laid.edges,
  }
}

const shifted = (edge: RoutedEdge, dx: number, dy: number): RoutedEdge => ({
  ...edge,
  points: edge.points.map(({ x, y }) => ({ x: x + dx, y: y + dy })),
})

/** Gives every box and edge its place on the whole drawing. */
export function absolute(box: Box, dx = 0, dy = 0): Box {
  const x = box.x + dx
  const y = box.y + dy
  return {
    ...box,
    x,
    y,
    children: box.children.map((child) => absolute(child, x, y)),
    edges: box.edges.map((edge) => shifted(edge, x, y)),
  }
}
