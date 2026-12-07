import type { ReactElement } from 'react'
import type { Step } from '@baori/contract'

import { kindWord } from '../../../diagram/words.js'
import type { StepState } from '../../../state/run-state.js'
import { UntrustedMark } from '../UntrustedMark.js'

export interface StepMarksProps {
  readonly step: Step
  readonly state?: StepState | undefined
}

const detailOf = (step: Step, state: StepState | undefined): string | undefined => {
  if (step.kind === 'ai') return step.model
  if (step.kind === 'tool') return step.access === 'write' ? 'writes' : 'reads'
  if (step.kind === 'memory') return `${step.verb}s ${step.memory}`
  if (step.kind === 'knowledge') return `searches ${step.set}`
  return step.kind !== 'approval' && state !== undefined && state.tries > 1
    ? `try ${String(state.tries)}`
    : undefined
}

const classesOf = (step: Step, state: StepState | undefined): readonly string[] => [
  ...new Set([
    ...(state?.dataClasses ?? []),
    ...('dataClasses' in step ? (step.dataClasses ?? []) : []),
  ]),
]

export const StepMarks = ({ step, state }: StepMarksProps): ReactElement => {
  const detail = detailOf(step, state)
  return (
    <span className="node-marks">
      <span className="node-kind">{kindWord(step.kind)}</span>
      {detail === undefined ? null : <span className="node-detail">{detail}</span>}
      {classesOf(step, state).map((name) => (
        <span key={name} className={`chip chip-${name}`}>
          {name}
        </span>
      ))}
      {step.untrusted === true ? <UntrustedMark where="node" /> : null}
    </span>
  )
}
