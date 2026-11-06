import type { ReactElement } from 'react'

import { statusWord } from '../../../diagram/words.js'
import type { StepState } from '../../../state/run-state.js'
import { Fact } from './Fact.js'
import { Payload } from './Payload.js'
import { RunFacts } from './RunFacts.js'

export interface WorkedDetailProps {
  readonly state: StepState
  readonly plain: boolean
}

const NO_INPUT = 'The stream carried no input for this step.'

export const WorkedDetail = ({ state, plain }: WorkedDetailProps): ReactElement => {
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
      {plain ? null : <RunFacts state={state} />}
    </>
  )
}
