import type { ReactElement } from 'react'
import type { Step } from '@baori/contract'

import { conditionOf, peopleOf, titleOf, type StatusWord } from '../../../diagram/words.js'
import type { StepState } from '../../../state/run-state.js'
import { GateFace } from './GateFace.js'
import { PlainFace } from './PlainFace.js'
import { StatusLine } from './StatusLine.js'
import { StepMarks } from './StepMarks.js'
import { joinedText, newestWords, streamState, textHidden } from '../../../state/stream/text.js'

export interface StepFaceProps {
  readonly step: Step
  readonly status: StatusWord
  readonly state?: StepState | undefined
  readonly sentence?: string | undefined
}

export const StepFace = ({ step, status, state, sentence }: StepFaceProps): ReactElement => {
  if (sentence !== undefined) return <PlainFace step={step} status={status} sentence={sentence} />
  if (step.kind === 'gate') return <GateFace step={step} status={status} />
  const condition = conditionOf(step)
  return (
    <>
      <StepMarks step={step} state={state} />
      {condition === undefined || step.kind !== 'approval' ? (
        <span className="node-title">{titleOf(step)}</span>
      ) : (
        <>
          <span className="sr-only">{titleOf(step)}</span>
          <span className="node-condition">{condition}</span>
          <span className="node-people">{peopleOf(step)}</span>
        </>
      )}
      <StatusLine status={status} />
      <LiveLine step={step} state={state} />
    </>
  )
}

/** The newest words of a live AI step's answer, short, on the step itself; the side panel holds the whole text. */
const LiveLine = ({ step, state }: Omit<StepFaceProps, 'status'>): ReactElement | null => {
  if (step.kind !== 'ai' || state?.stream === undefined || textHidden(step.output)) return null
  const where = streamState(state)
  if (where === 'done') return null
  return (
    <span className="node-stream" data-stream={where} aria-hidden="true">
      {newestWords(joinedText(state.stream))}
    </span>
  )
}
