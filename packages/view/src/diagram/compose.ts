import { layoutGraph, type RoutedEdge } from './layout.js'
import { GAPS } from './sizes.js'

interface LeafShape {
  readonly kind: 'leaf'
  readonly id: string
  readonly width: number
  readonly height: number
}

interface GroupShape {
  readonly kind: 'lanes' | 'chain'
  readonly id: string
  readonly framed?: boolean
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

const chainEdges = (ids: readonly string[]): { from: string; to: string }[] => {
  const edges: { from: string; to: string }[] = []
  let from: string | undefined
  for (const to of ids) {
    if (from !== undefined) edges.push({ from, to })
    from = to
  }
  return edges
}

const GROUP_GAPS = {
  lanes: { rankGap: 0, nodeGap: GAPS.lane },
  chain: { rankGap: GAPS.rank, nodeGap: GAPS.node },
} as const

const shifted = (edge: RoutedEdge, dx: number, dy: number): RoutedEdge => ({
  ...edge,
  points: edge.points.map(({ x, y }) => ({ x: x + dx, y: y + dy })),
})

/** Lays the inner subgraph out first, then hands the whole group back as one sized box. */
export function composeShape(shape: Shape): Box {
  if (shape.kind === 'leaf') {
    const { id, width, height } = shape
    return { id, x: 0, y: 0, width, height, children: [], edges: [] }
  }
  const inner = shape.children.map(composeShape)
  const ids = inner.map(({ id }) => id)
  const laid = layoutGraph({
    nodes: inner,
    edges: shape.kind === 'chain' ? chainEdges(ids) : [],
    ...GROUP_GAPS[shape.kind],
  })
  const pad = shape.framed === true ? GAPS.frame : 0
  const head = shape.framed === true ? GAPS.label : 0
  return {
    id: shape.id,
    x: 0,
    y: 0,
    width: laid.width + pad * 2,
    height: laid.height + pad * 2 + head,
    children: laid.nodes.map((child) => ({ ...child, x: child.x + pad, y: child.y + pad + head })),
    edges: laid.edges.map((edge) => shifted(edge, pad, pad + head)),
  }
}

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
