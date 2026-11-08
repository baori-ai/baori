import type { ReactElement } from 'react'
import type { Step } from '@baori/contract'

import { plainKind, type PlainStatus } from '../../../diagram/journey/plain-words.js'
import { JourneyChip } from './JourneyChip.js'

export interface FrameWordsProps {
  readonly step: Step
  readonly status: PlainStatus
  readonly name?: string | undefined
}

export const FrameWords = ({ step, status, name }: FrameWordsProps): ReactElement => (
  <>
    <span className="journey-kind">{plainKind(step)}</span>
    {name === undefined ? null : <span className="journey-name">{name}</span>}
    <JourneyChip status={status} />
  </>
)
