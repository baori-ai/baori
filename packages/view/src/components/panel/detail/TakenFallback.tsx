import type { ReactElement } from 'react'
import type { Step } from '@baori/contract'

import { titleOf } from '../../../diagram/words.js'
import type { StepState } from '../../../state/run-state.js'
import { Fact } from './Fact.js'

export interface TakenFallbackProps {
  readonly step?: Step | undefined
  readonly state?: StepState | undefined
}

/** The whole title of the fallback that took over: the step's box in a story may have room for the start of it only. */
export const TakenFallback = ({ step, state }: TakenFallbackProps): ReactElement | null =>
  state?.fallback === undefined || step?.orUse === undefined ? null : (
    <Fact label="Fallback" value={titleOf(step.orUse)} />
  )
