import { graphlib, layout } from '@dagrejs/dagre'

export const placed = (ids: readonly string[]): number => {
  const graph = new graphlib.Graph()
  graph.setGraph({ rankdir: 'LR' })
  for (const id of ids) graph.setNode(id, { width: 10, height: 10 })
  layout(graph)
  return graph.graph().width ?? 0
}
