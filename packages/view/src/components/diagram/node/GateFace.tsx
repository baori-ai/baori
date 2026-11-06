import type { ReactElement } from 'react'
import type { Step } from '@baori/contract'

import { conditionOf, titleOf, type StatusWord } from '../../../diagram/words.js'
import { StatusLine } from './StatusLine.js'

export interface GateFaceProps {
  readonly step: Step
  readonly status: StatusWord
}

export const GateFace = ({ step, status }: GateFaceProps): ReactElement => (
  <>
    <svg
      className="node-diamond"
      viewBox="0 0 100 100"
      preserveAspectRatio="none"
      aria-hidden="true"
    >
      <polygon points="50,1 99,50 50,99 1,50" />
    </svg>
    <span className="sr-only">{titleOf(step)}</span>
    <span className="node-condition">{conditionOf(step) ?? titleOf(step)}</span>
    <StatusLine status={status} />
  </>
)
