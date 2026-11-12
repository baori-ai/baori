import { layout } from '@dagrejs/dagre'

// '@dagrejs/dagre/dist/dagre.js' in a comment is fine
export const place = (graph: Parameters<typeof layout>[0]): void => {
  layout(graph)
}

export const name = 'place'
