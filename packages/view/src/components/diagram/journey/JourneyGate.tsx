import type { ReactElement } from 'react'
import type { Step } from '@baori/contract'

import { gateElse, gateQuestion, type PlainStatus } from '../../../diagram/journey/plain-words.js'
import { titleOf } from '../../../diagram/words.js'
import { stepIcon } from '../../../diagram/journey/step-icons.js'
import { JourneyChip } from './JourneyChip.js'
import { StepGlyph } from './StepGlyph.js'

export interface JourneyGateProps {
  readonly step: Step
  readonly status: PlainStatus
}

export const JourneyGate = ({ step, status }: JourneyGateProps): ReactElement => {
  const otherwise = gateElse(step)
  return (
    <>
      <svg
        className="node-diamond"
        viewBox="0 0 100 100"
        preserveAspectRatio="none"
        aria-hidden="true"
      >
        <polygon points="50,1 99,50 50,99 1,50" />
      </svg>
      <span className="sr-only">{titleOf(step)}</span>
      <StepGlyph icon={stepIcon(step)} />
      <span className="journey-kind">Check</span>
      <span className="journey-question">{gateQuestion(step)}</span>
      <JourneyChip status={status} word={status === 'done' ? 'yes' : undefined} />
      {otherwise === undefined ? null : <span className="journey-else">{otherwise}</span>}
    </>
  )
}
