import type { ReactElement } from 'react'

import { plainStatus, type PlainStatus } from '../../../diagram/journey/plain-words.js'

export interface JourneyChipProps {
  readonly status: PlainStatus
  readonly word?: string | undefined
}

export const JourneyChip = ({ status, word }: JourneyChipProps): ReactElement | null => {
  const said = word ?? plainStatus(status)
  if (said === '') return null
  return (
    <span
      data-journey-chip={status}
      className={`node-status journey-chip ${status === 'next' ? 'is-next' : ''}`}
      data-chip={status}
    >
      <span className="node-dot" aria-hidden="true" />
      {said}
    </span>
  )
}
