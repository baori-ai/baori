import * as dagre from '@dagrejs/dagre'

interface DagreApi {
  readonly layout: (graph: object) => void
}

const library = dagre as unknown as DagreApi

export const run = (graph: object): void => library.layout(graph)
