import type { graphlib } from '@dagrejs/dagre'

export const place = (graph: graphlib.Graph, id: string) => {
  const { x, y } = graph.node(id)
  return { x, y }
}
