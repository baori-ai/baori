import dagreLib from '@dagrejs/dagre'

type DagreRanker = { readonly rank: (graph: object) => void }

export const ranker = (): DagreRanker => ({ rank: (graph) => dagreLib.layout(graph as never) })

export const ok = true
