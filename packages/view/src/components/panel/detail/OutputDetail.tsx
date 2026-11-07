import type { ReactElement } from 'react'

import type { RunState } from '../../../state/run-state.js'
import { Fact } from './Fact.js'
import { Payload } from './Payload.js'

export interface OutputDetailProps {
  readonly run: RunState
}

export const OutputDetail = ({ run }: OutputDetailProps): ReactElement =>
  run.hasOutput ? (
    <Payload label="Output" value={run.output} />
  ) : (
    <Fact label="Output" value="This run has no output yet." />
  )
