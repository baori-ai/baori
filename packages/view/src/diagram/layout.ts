import { Graph, layout, type EdgeLabel, type GraphLabel, type NodeLabel } from '@dagrejs/dagre'

export interface Point {
  readonly x: number
  readonly y: number
}

interface SizedNode {
  readonly id: string
  readonly width: number
  readonly height: number
}

interface EdgeRequest {
  readonly from: string
  readonly to: string
}

export interface LayoutInput<N extends SizedNode = SizedNode> {
  readonly nodes: readonly N[]
  readonly edges: readonly EdgeRequest[]
  readonly rankGap: number
  readonly nodeGap: number
}

export interface PlacedNode extends SizedNode {
  readonly x: number
  readonly y: number
}

export interface RoutedEdge extends EdgeRequest {
  readonly points: readonly Point[]
}

export interface Layout<N extends SizedNode = SizedNode> {
  readonly nodes: readonly (N & PlacedNode)[]
  readonly edges: readonly RoutedEdge[]
  readonly width: number
  readonly height: number
}

export const pointsOf = (label: EdgeLabel): readonly Point[] => label.points ?? []

export function layoutGraph<N extends SizedNode>(input: LayoutInput<N>): Layout<N> {
  const graph = new Graph<GraphLabel, NodeLabel, EdgeLabel>()
  graph.setGraph({
    rankdir: 'LR',
    ranksep: input.rankGap,
    nodesep: input.nodeGap,
    marginx: 0,
    marginy: 0,
  })
  graph.setDefaultEdgeLabel(() => ({}))
  for (const { id, width, height } of input.nodes) graph.setNode(id, { width, height })
  for (const { from, to } of input.edges) graph.setEdge(from, to)
  layout(graph)
  const { width = 0, height = 0 } = graph.graph()
  return {
    nodes: input.nodes.map((node) => {
      const { x = 0, y = 0 } = graph.node(node.id)
      return { ...node, x: x - node.width / 2, y: y - node.height / 2 }
    }),
    edges: input.edges.map(({ from, to }) => ({
      from,
      to,
      points: pointsOf(graph.edge(from, to)),
    })),
    width,
    height,
  }
}
