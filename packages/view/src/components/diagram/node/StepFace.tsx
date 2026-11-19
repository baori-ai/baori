import type { ReactElement } from 'react'
import type { Step } from '@baori/contract'

import { conditionOf, peopleOf, titleOf, type StatusWord } from '../../../diagram/words.js'
import type { StepState } from '../../../state/run-state.js'
import { GateFace } from './GateFace.js'
import { LiveLine } from './lines/LiveLine.js'
import { ModeLine } from './lines/ModeLine.js'
import { PlainFace } from './PlainFace.js'
import { StatusLine } from './StatusLine.js'
import { StepMarks } from './StepMarks.js'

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
      <ModeLine state={state} />
      <LiveLine step={step} state={state} />
    </>
  )
}
