import type { graphlib } from '@dagrejs/dagre'

export const corner = (graph: graphlib.Graph, id: string, width: number, height: number) => {
  const { x = 0, y = 0 } = graph.node(id)
  return { left: x - width / 2, top: y - height / 2 }
}
