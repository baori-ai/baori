import type { ReactElement } from 'react'
import type { Step } from '@baori/contract'

import { gateElse, gateQuestion, type PlainStatus } from '../../../diagram/journey/plain-words.js'
import { titleOf } from '../../../diagram/words.js'
import { JourneyChip } from './JourneyChip.js'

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
      <span className="journey-kind">Check</span>
      <span className="journey-question">{gateQuestion(step)}</span>
      <JourneyChip status={status} word={status === 'done' ? 'Passed' : undefined} />
      {otherwise === undefined ? null : <span className="journey-else">{otherwise}</span>}
    </>
  )
}
