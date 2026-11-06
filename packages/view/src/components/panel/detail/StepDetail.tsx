import type { ReactElement } from 'react'
import type { Step } from '@baori/contract'

import { statusWord } from '../../../diagram/words.js'
import type { StepState } from '../../../state/run-state.js'
import { AiFacts } from './AiFacts.js'
import { Fact } from './Fact.js'
import { WorkedDetail } from './WorkedDetail.js'

export interface StepDetailProps {
  readonly step?: Step | undefined
  readonly state?: StepState | undefined
  readonly plain?: boolean | undefined
}

export const StepDetail = ({ step, state, plain = false }: StepDetailProps): ReactElement => (
  <>
    {state === undefined ? (
      <Fact label="State" value={statusWord('idle')} />
    ) : (
      <WorkedDetail state={state} plain={plain} />
    )}
    {step?.kind === 'ai' && !plain ? <AiFacts prompt={step.prompt} model={step.model} /> : null}
  </>
)
