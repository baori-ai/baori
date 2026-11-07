import type { ReactElement } from 'react'

import type { StepState } from '../../../state/run-state.js'
import { Fact } from './Fact.js'

export interface RunFactsProps {
  readonly state: StepState
}

const UNKNOWN = 'outcome unknown, reconciling'

export const RunFacts = ({ state }: RunFactsProps): ReactElement => (
  <>
    {state.reads.length === 0 ? null : (
      <Fact
        label={state.readsPartial ? 'Reads, which may be incomplete' : 'Reads'}
        value={state.reads.join(', ')}
        mono
      />
    )}
    {state.fallback === undefined ? null : (
      <Fact label="Fallback taken" value={state.fallback.path} mono />
    )}
    {state.tries === 0 || state.kind === 'approval' ? null : (
      <Fact label="Tries" value={String(state.tries)} />
    )}
    {state.write === undefined ? null : (
      <Fact
        label="Write"
        value={state.write.outcome === 'unknown' ? UNKNOWN : (state.write.outcome ?? 'sent')}
      />
    )}
  </>
)
