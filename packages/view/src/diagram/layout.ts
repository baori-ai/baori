import * as dagre from '@dagrejs/dagre'

interface DagreGraph {
  readonly setGraph: (label: object) => void
  readonly setDefaultEdgeLabel: (make: () => object) => void
  readonly setNode: (id: string, size: object) => void
  readonly setEdge: (from: string, to: string) => void
  readonly graph: () => { readonly width: number; readonly height: number }
  readonly node: (id: string) => { readonly x: number; readonly y: number }
  readonly edge: (from: string, to: string) => { readonly points: readonly Point[] }
}

interface DagreApi {
  readonly graphlib: { readonly Graph: new () => DagreGraph }
  readonly layout: (graph: DagreGraph) => void
}

const library = dagre as unknown as DagreApi

export interface Point {
  readonly x: number
  readonly y: number
}

export interface SizedNode {
  readonly id: string
  readonly width: number
  readonly height: number
}

export interface EdgeRequest {
  readonly from: string
  readonly to: string
}

export interface LayoutInput {
  readonly nodes: readonly SizedNode[]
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

export interface Layout {
  readonly nodes: readonly PlacedNode[]
  readonly edges: readonly RoutedEdge[]
  readonly width: number
  readonly height: number
}

export function layoutGraph(input: LayoutInput): Layout {
  const graph = new library.graphlib.Graph()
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
  library.layout(graph)
  const size = graph.graph()
  return {
    nodes: input.nodes.map((node) => {
      const { x, y } = graph.node(node.id)
      return { ...node, x: x - node.width / 2, y: y - node.height / 2 }
    }),
    edges: input.edges.map(({ from, to }) => ({
      from,
      to,
      points: graph.edge(from, to).points,
    })),
    width: size.width,
    height: size.height,
  }
}
