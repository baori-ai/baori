import { useEffect, useState, type ReactElement } from 'react'

import type { Clock } from '../data/clock.js'
import type { RunState } from '../state/run-state.js'
import { clockText, runClockMs } from '../state/selectors.js'

export interface RunClockProps {
  readonly run: RunState
  readonly ticking: boolean
  readonly clock: Clock
}

const SECOND = 1000

export const RunClock = ({ run, ticking, clock }: RunClockProps): ReactElement => {
  const [now, setNow] = useState(() => clock.now())
  useEffect(() => {
    if (!ticking) return undefined
    return clock.every(SECOND, () => {
      setNow(clock.now())
    })
  }, [ticking, clock])
  const read = ticking ? Math.max(now, run.lastAt ?? 0) : (run.lastAt ?? 0)
  return (
    <span className="meter" data-clock="run">
      {clockText(runClockMs(run, read))}
    </span>
  )
}
