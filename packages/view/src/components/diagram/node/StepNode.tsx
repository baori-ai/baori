import type { ReactElement } from 'react'
import type { Step } from '@baori/contract'

import type { GraphNode } from '../../../diagram/plan-graph.js'
import { titleOf, toneOf, type StatusWord } from '../../../diagram/words.js'
import type { StepState } from '../../../state/run-state.js'
import { JourneyFace } from '../journey/JourneyFace.js'
import { DraftMark } from './DraftMark.js'
import { ExpandButton } from './ExpandButton.js'
import { StepFace } from './StepFace.js'

export interface StepNodeProps {
  readonly node: GraphNode
  readonly state?: StepState | undefined
  readonly sentence?: string | undefined
  readonly selected: boolean
  readonly holding: boolean
  readonly onOpen: (path: string) => void
  readonly onExpand?: ((path: string) => void) | undefined
  readonly plain?: boolean
  readonly next?: boolean
}

const fallbackOf = (step: Step): string | undefined =>
  step.orUse === undefined ? undefined : titleOf(step.orUse)

const faceOf = (props: StepNodeProps, step: Step, status: StatusWord): ReactElement => {
  const { state } = props
  if (props.plain !== true) {
    return <StepFace step={step} status={status} state={state} sentence={props.sentence} />
  }
  return (
    <JourneyFace
      step={step}
      status={props.next === true ? 'next' : status}
      untrusted={state?.untrusted === true}
      fallback={state?.fallback === undefined ? undefined : fallbackOf(step)}
    />
  )
}

const SHAPES: Readonly<Record<string, string>> = { gate: 'node-gate', approval: 'node-approval' }

const classesOf = (step: Step, status: StatusWord, props: StepNodeProps): string =>
  [
    'node',
    `tone-${toneOf(status)}`,
    SHAPES[step.kind] ?? '',
    props.selected ? 'is-selected' : '',
    props.holding ? 'is-holding' : '',
    props.state?.untrusted === true || step.untrusted === true ? 'is-untrusted' : '',
  ].join(' ')

export const StepNode = (props: StepNodeProps): ReactElement | null => {
  const { node, state, sentence, onOpen, onExpand } = props
  const { step } = node
  if (step === undefined) return null
  const status = state?.status ?? 'idle'
  const title = sentence ?? titleOf(step)
  return (
    <foreignObject x={node.x} y={node.y} width={node.width} height={node.height}>
      <div className="node-box">
        <button
          type="button"
          className={classesOf(step, status, props)}
          data-step={node.path}
          data-status={status}
          onClick={() => {
            onOpen(node.path)
          }}
        >
          {faceOf(props, step, status)}
          <DraftMark path={node.path} />
        </button>
        {onExpand === undefined ? null : (
          <ExpandButton path={node.path} name={title} open={false} onExpand={onExpand} />
        )}
      </div>
    </foreignObject>
  )
}
