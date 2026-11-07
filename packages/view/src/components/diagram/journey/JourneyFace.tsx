import type { ReactElement } from 'react'
import type { Step } from '@baori/contract'

import { plainKind, type PlainStatus } from '../../../diagram/journey/plain-words.js'
import { titleOf } from '../../../diagram/words.js'
import { JourneyChip } from './JourneyChip.js'
import { JourneyGate } from './JourneyGate.js'

export interface JourneyFaceProps {
  readonly step: Step
  readonly status: PlainStatus
}

export const JourneyFace = ({ step, status }: JourneyFaceProps): ReactElement => {
  if (step.kind === 'gate') return <JourneyGate step={step} status={status} />
  return (
    <>
      <span className="journey-kind">{plainKind(step)}</span>
      <span className="journey-title">{titleOf(step)}</span>
      <JourneyChip status={status} />
    </>
  )
}
