import type { ReactElement } from 'react'

import { OUTPUT, type GraphNode } from '../../diagram/plan-graph.js'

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

const OutputButton = ({ done, onOpen }: EndPointProps): ReactElement => (
  <button
    type="button"
    className={`end end-output ${done ? 'is-done' : ''}`}
    data-step={OUTPUT}
    aria-label={done ? 'Output, done' : 'Output, not yet'}
    onClick={() => {
      onOpen(OUTPUT)
    }}
  >
    <span className="end-word">{done ? 'done' : 'not yet'}</span>
    <span className="end-label">output</span>
  </button>
)

export const EndPoint = (props: EndPointProps): ReactElement => {
  const { node } = props
  return (
    <foreignObject x={node.x} y={node.y} width={node.width} height={node.height}>
      {node.kind === 'output' ? (
        <OutputButton {...props} />
      ) : (
        <div className={`end end-${node.kind}`}>
          <span className="end-word">{WORDS[node.kind]}</span>
          <span className="end-label">{node.label}</span>
        </div>
      )}
    </foreignObject>
  )
}
