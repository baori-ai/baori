import type { ReactElement, ReactNode } from 'react'
import type { Step } from '@baori/contract'

import type { GraphNode } from '../../../diagram/plan-graph.js'
import { kindWord, statusWord, titleOf, toneOf, type StatusWord } from '../../../diagram/words.js'
import type { StepState } from '../../../state/run-state.js'
import { FrameWords } from '../journey/FrameWords.js'

export interface LaneBlockProps {
  readonly node: GraphNode
  readonly state?: StepState | undefined
  readonly sentence?: string | undefined
  /** The group's word in place of its kind's: a loop's word with its item count. */
  readonly word?: string | undefined
  readonly onOpen: (path: string) => void
  readonly plain?: boolean
  readonly next?: boolean
}

const labelOf = (props: LaneBlockProps, step: Step, status: StatusWord): ReactNode =>
  props.plain === true ? (
    <FrameWords step={step} status={props.next === true ? 'next' : status} />
  ) : (
    `${props.sentence ?? props.word ?? kindWord(step.kind)}, ${statusWord(status)}`
  )

export const LaneBlock = (props: LaneBlockProps): ReactElement | null => {
  const { node, state, sentence, onOpen } = props
  const { step } = node
  if (step === undefined) return null
  const status = state?.status ?? 'idle'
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
          <span className="sr-only">{sentence ?? titleOf(step)}</span>
          {labelOf(props, step, status)}
        </button>
      </foreignObject>
    </g>
  )
}
