import type { ReactElement, ReactNode } from 'react'
import type { Step } from '@baori/contract'

import type { GraphNode } from '../../../diagram/plan-graph.js'
import { agentName } from '../../../diagram/journey/plain-words.js'
import { statusWord, titleOf, toneOf, type StatusWord } from '../../../diagram/words.js'
import type { StepState } from '../../../state/run-state.js'
import { FrameWords } from '../journey/FrameWords.js'
import { ExpandButton } from './ExpandButton.js'

export interface SubAgentFrameProps {
  readonly node: GraphNode
  readonly state?: StepState | undefined
  readonly sentence?: string | undefined
  readonly onOpen: (path: string) => void
  readonly onExpand: (path: string) => void
  readonly plain?: boolean
  readonly next?: boolean
}

const labelOf = (props: SubAgentFrameProps, step: Step, status: StatusWord): ReactNode =>
  props.plain === true ? (
    <FrameWords step={step} status={props.next === true ? 'next' : status} name={agentName(step)} />
  ) : (
    `${props.sentence ?? titleOf(step)}, ${statusWord(status)}`
  )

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
            onClick={() => {
              onOpen(node.path)
            }}
          >
            {labelOf(props, step, status)}
          </button>
          {props.plain === true ? null : (
            <ExpandButton path={node.path} name={title} open onExpand={onExpand} />
          )}
        </div>
      </foreignObject>
    </g>
  )
}
