import type { ReactElement } from 'react'

import type { GraphNode } from '../../diagram/plan-graph.js'
import type { DiagramProps } from './Diagram.js'
import { EndPoint } from './node/EndPoint.js'
import { LaneBlock } from './node/LaneBlock.js'
import { StepNode } from './node/StepNode.js'
import { SubAgentFrame } from './node/SubAgentFrame.js'

export interface NodeOfProps {
  readonly node: GraphNode
  readonly drawing: DiagramProps
}

const isEnd = ({ kind }: GraphNode): boolean =>
  kind !== 'step' && kind !== 'lanes' && kind !== 'frame'

export const NodeOf = ({ node, drawing }: NodeOfProps): ReactElement => {
  const { run, panel, onOpen, onExpand, sentences } = drawing
  if (isEnd(node)) return <EndPoint node={node} done={run.hasOutput} onOpen={onOpen} />
  const state = run.steps[node.path]
  const sentence = sentences?.get(node.path)
  if (node.kind === 'lanes') {
    return <LaneBlock node={node} onOpen={onOpen} state={state} sentence={sentence} />
  }
  if (node.kind === 'frame') {
    return (
      <SubAgentFrame
        node={node}
        onOpen={onOpen}
        onExpand={onExpand}
        state={state}
        sentence={sentence}
      />
    )
  }
  return (
    <StepNode
      node={node}
      selected={panel === node.path}
      holding={run.approvals[node.path]?.status === 'pending'}
      onOpen={onOpen}
      state={state}
      sentence={sentence}
      onExpand={node.collapsed === true ? onExpand : undefined}
    />
  )
}
