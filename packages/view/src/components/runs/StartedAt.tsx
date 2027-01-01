import type { ReactElement } from 'react'

import { startedAt, startTime } from '../../state/search/run-times.js'

export interface StartedAtProps {
  readonly created: string
}

/** A run's start time and zone. A narrow page may wrap it between the two, and nowhere else. */
export const StartedAt = ({ created }: StartedAtProps): ReactElement => {
  const start = startTime(created)
  if (start === undefined) return <span className="start-part">{startedAt(created)}</span>
  return (
    <>
      <span className="start-part">{start.time}</span>{' '}
      <span className="start-part">{start.zone}</span>
    </>
  )
}
