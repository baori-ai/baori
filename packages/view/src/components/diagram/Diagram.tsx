import type { ReactElement } from 'react'

import { lineState } from '../../diagram/edges.js'
import type { Sentences } from '../../diagram/explain.js'
import type { GraphEdge, GraphNode, PlanGraph } from '../../diagram/plan-graph.js'
import type { RunState } from '../../state/run-state.js'
import { EdgeLine } from './EdgeLine.js'
import { NodeOf } from './NodeOf.js'

export interface DiagramProps {
  readonly graph: PlanGraph
  readonly run: RunState
  readonly live: boolean
  readonly panel?: string | undefined
  readonly scale: number
  readonly sentences?: Sentences | undefined
  readonly onOpen: (path: string) => void
  readonly onExpand: (path: string) => void
}

const isTechnicalEdge = ({ kind }: GraphEdge): boolean => kind !== 'flow'
const isTechnicalNode = ({ kind }: GraphNode): boolean => kind === 'tool' || kind === 'channel'

export const Diagram = (props: DiagramProps): ReactElement => {
  const { graph, run, live, scale, sentences } = props
  const plain = sentences !== undefined
  const edges = plain ? graph.edges.filter((edge) => !isTechnicalEdge(edge)) : graph.edges
  const nodes = plain ? graph.nodes.filter((node) => !isTechnicalNode(node)) : graph.nodes
  return (
    <svg
      className={`diagram ${plain ? 'is-explain' : ''}`}
      role="group"
      aria-label="The living diagram of this agent"
      width={graph.width * scale}
      height={graph.height * scale}
      viewBox={`0 0 ${String(graph.width)} ${String(graph.height)}`}
    >
      {edges.map((edge) => (
        <EdgeLine key={edge.id} edge={edge} state={lineState(edge, run, live)} marks={!plain} />
      ))}
      {nodes.map((node) => (
        <NodeOf key={node.id} node={node} drawing={props} />
      ))}
    </svg>
  )
}
