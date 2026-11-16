import type { graphlib } from '@dagrejs/dagre'

export function Edge({ graph, from }: { graph: graphlib.Graph; from: string }) {
  return <circle cx={graph.node(from).x} cy={graph.node(from)?.y} r={2} />
}
