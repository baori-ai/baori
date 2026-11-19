import type { ReactElement } from 'react'

import { isLoop, itemCount, type GraphNode } from '../../diagram/plan-graph.js'
import { loopWords } from '../../diagram/words.js'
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

const groupOf = (node: GraphNode, drawing: DiagramProps): ReactElement => {
  const { run, onOpen, onExpand, sentences, journey } = drawing
  const plain = journey !== undefined
  const next = journey?.next === node.path
  const state = run.steps[node.path]
  const counted = isLoop(node.step)
    ? loopWords(node.step?.kind ?? '', itemCount(node.path, Object.keys(run.steps)))
    : undefined
  const sentence = sentences?.get(node.path)
  if (node.kind === 'lanes') {
    return (
      <LaneBlock
        node={node}
        onOpen={onOpen}
        state={state}
        sentence={sentence}
        word={counted}
        plain={plain}
        next={next}
      />
    )
  }
  return (
    <SubAgentFrame
      node={node}
      onOpen={onOpen}
      onExpand={onExpand}
      state={state}
      sentence={sentence}
      plain={plain}
      next={next}
    />
  )
}

export const NodeOf = ({ node, drawing }: NodeOfProps): ReactElement => {
  const { run, panel, onOpen, onExpand, sentences, journey } = drawing
  const plain = journey !== undefined
  if (isEnd(node)) {
    return (
      <EndPoint
        node={node}
        done={run.hasOutput}
        onOpen={onOpen}
        plain={plain}
        ending={journey?.ending}
      />
    )
  }
  if (node.kind === 'lanes' || node.kind === 'frame') return groupOf(node, drawing)
  const state = run.steps[node.path]
  const sentence = sentences?.get(node.path)
  return (
    <StepNode
      node={node}
      selected={panel === node.path}
      holding={run.approvals[node.path]?.status === 'pending'}
      onOpen={onOpen}
      state={state}
      sentence={sentence}
      onExpand={node.collapsed === true && !plain ? onExpand : undefined}
      plain={plain}
      next={journey?.next === node.path}
    />
  )
}
