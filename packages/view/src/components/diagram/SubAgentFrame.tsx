import type { ReactElement } from 'react'

import type { GraphNode } from '../../diagram/plan-graph.js'
import { statusWord, titleOf, toneOf } from '../../diagram/words.js'
import type { StepState } from '../../state/run-state.js'
import { ExpandButton } from './ExpandButton.js'

export interface SubAgentFrameProps {
  readonly node: GraphNode
  readonly state?: StepState
  readonly sentence?: string
  readonly onOpen: (path: string) => void
  readonly onExpand: (path: string) => void
}

export const SubAgentFrame = (props: SubAgentFrameProps): ReactElement | null => {
  const { node, state, sentence, onOpen, onExpand } = props
  const { step } = node
  if (step === undefined) return null
  const status = state?.status ?? 'idle'
  const title = sentence ?? titleOf(step)
  return (
    <g className={`frame tone-${toneOf(status)}`}>
      <rect
        className="frame-line"
        x={node.x}
        y={node.y}
        width={node.width}
        height={node.height}
        rx="16"
      />
      <foreignObject x={node.x} y={node.y} width={node.width} height="40">
        <div className="frame-head">
          <button
            type="button"
            className="frame-label"
            data-step={node.path}
            data-status={status}
            aria-label={`${title}, ${statusWord(status)}`}
            onClick={() => {
              onOpen(node.path)
            }}
          >
            {title}, {statusWord(status)}
          </button>
          <ExpandButton path={node.path} name={title} open onExpand={onExpand} />
        </div>
      </foreignObject>
    </g>
  )
}
