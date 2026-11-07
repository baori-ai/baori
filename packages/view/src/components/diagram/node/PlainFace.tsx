import type { ReactElement } from 'react'
import type { Step } from '@baori/contract'

import { conditionOf, type StatusWord } from '../../../diagram/words.js'
import { StatusLine } from './StatusLine.js'

export interface PlainFaceProps {
  readonly step: Step
  readonly status: StatusWord
  readonly sentence: string
}

export const PlainFace = ({ step, status, sentence }: PlainFaceProps): ReactElement => (
  <>
    <span className="node-title">{sentence}</span>
    {step.kind === 'approval' ? <span className="node-condition">{conditionOf(step)}</span> : null}
    <StatusLine status={status} />
  </>
)
