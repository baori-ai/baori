import type { Step } from '@baori/contract'
import type { ReactElement } from 'react'

import { conditionOf, peopleOf, statusWord, titleOf, type StatusWord } from '../../diagram/words.js'
import type { StepState } from '../../state/run-state.js'
import { StepMarks } from './StepMarks.js'

export interface StepFaceProps {
  readonly step: Step
  readonly status: StatusWord
  readonly state?: StepState
  readonly sentence?: string
}

const Status = ({ status }: { readonly status: StatusWord }): ReactElement => (
  <span className="node-status">
    <span className="node-dot" aria-hidden="true" />
    {statusWord(status)}
  </span>
)

const Gate = ({ step, status }: StepFaceProps): ReactElement => (
  <>
    <svg
      className="node-diamond"
      viewBox="0 0 100 100"
      preserveAspectRatio="none"
      aria-hidden="true"
    >
      <polygon points="50,1 99,50 50,99 1,50" />
    </svg>
    <span className="node-condition">{conditionOf(step) ?? titleOf(step)}</span>
    <Status status={status} />
  </>
)

const Plain = ({ step, status, sentence }: StepFaceProps): ReactElement => (
  <>
    <span className="node-title">{sentence}</span>
    {step.kind === 'approval' ? <span className="node-condition">{conditionOf(step)}</span> : null}
    <Status status={status} />
  </>
)

export const StepFace = ({ step, status, state, sentence }: StepFaceProps): ReactElement => {
  if (sentence !== undefined) return <Plain step={step} status={status} sentence={sentence} />
  if (step.kind === 'gate') return <Gate step={step} status={status} />
  const condition = conditionOf(step)
  const marks = state === undefined ? {} : { state }
  return (
    <>
      <StepMarks step={step} {...marks} />
      {condition === undefined || step.kind !== 'approval' ? (
        <span className="node-title">{titleOf(step)}</span>
      ) : (
        <>
          <span className="node-condition">{condition}</span>
          <span className="node-people">{peopleOf(step)}</span>
        </>
      )}
      <Status status={status} />
    </>
  )
}
