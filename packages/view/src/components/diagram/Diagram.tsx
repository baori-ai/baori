import type { ReactElement } from 'react'

import { lineState } from '../../diagram/edges.js'
import type { GraphNode, PlanGraph } from '../../diagram/plan-graph.js'
import type { RunState } from '../../state/run-state.js'
import { EdgeLine } from './EdgeLine.js'
import { EndPoint } from './EndPoint.js'
import { LaneBlock } from './LaneBlock.js'
import { StepNode } from './StepNode.js'
import { SubAgentFrame } from './SubAgentFrame.js'

export interface DiagramProps {
  readonly graph: PlanGraph
  readonly run: RunState
  readonly live: boolean
  readonly panel?: string
  readonly scale: number
  readonly onOpen: (path: string) => void
  readonly onExpand: (path: string) => void
}

const isEnd = ({ kind }: GraphNode): boolean =>
  kind !== 'step' && kind !== 'lanes' && kind !== 'frame'

const NodeOf = (props: DiagramProps & { readonly node: GraphNode }): ReactElement => {
  const { node, run, panel, onOpen, onExpand } = props
  if (isEnd(node)) return <EndPoint node={node} done={run.hasOutput} onOpen={onOpen} />
  const state = run.steps[node.path]
  const part = state === undefined ? {} : { state }
  if (node.kind === 'lanes') return <LaneBlock node={node} onOpen={onOpen} {...part} />
  if (node.kind === 'frame') {
    return <SubAgentFrame node={node} onOpen={onOpen} onExpand={onExpand} {...part} />
  }
  return (
    <StepNode
      node={node}
      selected={panel === node.path}
      holding={run.approvals[node.path]?.status === 'pending'}
      onOpen={onOpen}
      {...part}
      {...(node.collapsed === true ? { onExpand } : {})}
    />
  )
}

export const Diagram = (props: DiagramProps): ReactElement => {
  const { graph, run, live, scale } = props
  return (
    <svg
      className="diagram"
      role="group"
      aria-label="The living diagram of this agent"
      width={graph.width * scale}
      height={graph.height * scale}
      viewBox={`0 0 ${String(graph.width)} ${String(graph.height)}`}
    >
      {graph.edges.map((edge) => (
        <EdgeLine key={edge.id} edge={edge} state={lineState(edge, run, live)} marks />
      ))}
      {graph.nodes.map((node) => (
        <NodeOf key={node.id} {...props} node={node} />
      ))}
    </svg>
  )
}
