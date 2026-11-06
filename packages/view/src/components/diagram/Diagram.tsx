import type { ReactElement } from 'react'

import { lineState } from '../../diagram/edges.js'
import type { Sentences } from '../../diagram/explain.js'
import type { GraphEdge, GraphNode, PlanGraph } from '../../diagram/plan-graph.js'
import type { RunState } from '../../state/run-state.js'
import { defined } from '../defined.js'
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
  readonly sentences?: Sentences
  readonly onOpen: (path: string) => void
  readonly onExpand: (path: string) => void
}

const isEnd = ({ kind }: GraphNode): boolean =>
  kind !== 'step' && kind !== 'lanes' && kind !== 'frame'

const NodeOf = (props: DiagramProps & { readonly node: GraphNode }): ReactElement => {
  const { node, run, panel, onOpen, onExpand, sentences } = props
  if (isEnd(node)) return <EndPoint node={node} done={run.hasOutput} onOpen={onOpen} />
  const state = run.steps[node.path]
  const sentence = sentences?.get(node.path)
  const part = { ...defined('state', state), ...defined('sentence', sentence) }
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
        <NodeOf key={node.id} {...props} node={node} />
      ))}
    </svg>
  )
}
