import type { ReactElement } from 'react'

import type { GraphNode } from '../../../diagram/plan-graph.js'
import { kindWord, statusWord, titleOf, toneOf } from '../../../diagram/words.js'
import type { StepState } from '../../../state/run-state.js'

export interface LaneBlockProps {
  readonly node: GraphNode
  readonly state?: StepState | undefined
  readonly sentence?: string | undefined
  readonly onOpen: (path: string) => void
}

export const LaneBlock = ({
  node,
  state,
  sentence,
  onOpen,
}: LaneBlockProps): ReactElement | null => {
  const { step } = node
  if (step === undefined) return null
  const status = state?.status ?? 'idle'
  const title = sentence ?? titleOf(step)
  return (
    <g className={`lanes tone-${toneOf(status)}`}>
      <rect
        className="lanes-frame"
        x={node.x}
        y={node.y}
        width={node.width}
        height={node.height}
        rx="8"
      />
      <foreignObject x={node.x} y={node.y} width={node.width} height="32">
        <button
          type="button"
          className="lanes-label"
          data-step={node.path}
          data-status={status}
          onClick={() => {
            onOpen(node.path)
          }}
        >
          <span className="sr-only">{title}</span>
          {sentence ?? kindWord(step.kind)}, {statusWord(status)}
        </button>
      </foreignObject>
    </g>
  )
}
