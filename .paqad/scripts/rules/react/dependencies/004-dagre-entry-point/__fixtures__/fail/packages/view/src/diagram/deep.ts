import { layout } from '@dagrejs/dagre/dist/dagre.esm.js'

export const place = (graph: never): void => {
  layout(graph)
}

export const name = 'deep'
