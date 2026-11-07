import { useEffect, useState, type ReactElement } from 'react'

import type { Clock } from '../../../data/clock.js'
import type { ApprovalState } from '../../../state/run-state.js'
import { deadlineOf, deadlineText } from '../../../state/selectors.js'

export interface CountdownProps {
  readonly approval: ApprovalState
  readonly clock: Clock
}

const SECOND = 1000

export const Countdown = ({ approval, clock }: CountdownProps): ReactElement | null => {
  const [now, setNow] = useState(() => clock.now())
  useEffect(
    () =>
      clock.every(SECOND, () => {
        setNow(clock.now())
      }),
    [clock],
  )
  const deadline = deadlineOf(approval, now)
  if (deadline === undefined) return null
  return (
    <span className="countdown" data-countdown="yes">
      {deadline.open ? deadlineText(deadline.leftMs) : 'past its deadline'}
    </span>
  )
}
