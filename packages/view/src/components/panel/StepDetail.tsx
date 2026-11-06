import type { Step } from '@baori/contract'
import type { ReactElement } from 'react'

import { statusWord } from '../../diagram/words.js'
import type { StepState } from '../../state/run-state.js'
import { defined } from '../defined.js'
import { AiFacts } from './AiFacts.js'
import { Fact } from './Fact.js'
import { Payload } from './Payload.js'
import { RunFacts } from './RunFacts.js'

export interface StepDetailProps {
  readonly step?: Step
  readonly state?: StepState
}

const NO_INPUT = 'The stream carried no input for this step.'

const Worked = ({ state }: { readonly state: StepState }): ReactElement => {
  const said = state.error ?? state.sentence
  return (
    <>
      <Fact label="State" value={statusWord(state.status)} />
      {said === undefined || said === '' ? null : <p className="said">{said}</p>}
      {state.hasInput ? (
        <Payload label="Input" value={state.input} />
      ) : (
        <Fact label="Input" value={NO_INPUT} />
      )}
      {state.hasOutput ? <Payload label="Output" value={state.output} /> : null}
      <RunFacts state={state} />
    </>
  )
}

export const StepDetail = ({ step, state }: StepDetailProps): ReactElement => (
  <>
    {state === undefined ? (
      <Fact label="State" value={statusWord('idle')} />
    ) : (
      <Worked state={state} />
    )}
    {step?.kind === 'ai' ? (
      <AiFacts {...defined('prompt', step.prompt)} {...defined('model', step.model)} />
    ) : null}
  </>
)
