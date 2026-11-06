import type { ReactElement } from 'react'

import type { GraphNode } from '../../../diagram/plan-graph.js'
import { OutputButton } from './OutputButton.js'

export interface EndPointProps {
  readonly node: GraphNode
  readonly done: boolean
  readonly onOpen: (path: string) => void
}

const WORDS: Readonly<Record<string, string>> = {
  entry: 'entry',
  tool: 'tool',
  channel: 'channel',
}

export const EndPoint = ({ node, done, onOpen }: EndPointProps): ReactElement => (
  <foreignObject x={node.x} y={node.y} width={node.width} height={node.height}>
    {node.kind === 'output' ? (
      <OutputButton done={done} onOpen={onOpen} />
    ) : (
      <div className={`end end-${node.kind}`}>
        <span className="end-word">{WORDS[node.kind]}</span>
        <span className="end-label">{node.label}</span>
      </div>
    )}
  </foreignObject>
)
