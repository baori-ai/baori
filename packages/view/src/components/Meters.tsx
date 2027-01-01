import type { ReactElement } from 'react'
import type { Plan } from '@baori/contract'

import type { Clock } from '../data/clock.js'
import { isLive } from '../state/run-state.js'
import { stepCount } from '../state/selectors.js'
import type { ViewState } from '../state/view-state.js'
import { RunClock } from './RunClock.js'

export interface MetersProps {
  readonly state: ViewState
  readonly plan?: Plan | undefined
  readonly clock: Clock
}

export const Meters = ({ state, plan, clock }: MetersProps): ReactElement => {
  const ticking = isLive(state.run.status) && !state.streamGone && !state.guardGone && !state.replay
  const { settled, total } = stepCount(state.run, plan?.steps)
  return (
    <>
      <span className="meter" data-counter="steps">
        {settled} of {total} steps
      </span>
      <RunClock run={state.run} ticking={ticking} clock={clock} />
    </>
  )
}
