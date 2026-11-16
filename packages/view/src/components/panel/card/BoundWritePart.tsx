import type { ReactElement } from 'react'

import type { BoundWrite } from '../../../diagram/plan-steps.js'
import { LockMark } from '../../diagram/LockMark.js'

const LOCK_AT = { x: 0, y: 0 }

export interface BoundWritePartProps {
  readonly write: BoundWrite
}

/** What this answer lets happen: the write's sentence, and the lock and tool the guard checks. */
export const BoundWritePart = ({ write }: BoundWritePartProps): ReactElement => (
  <div className="fact" data-bound-write={write.tool ?? ''}>
    <span className="panel-word">What will change</span>
    <span>{write.title}</span>
    {write.tool === undefined ? null : (
      <span className="bound-tool">
        <svg className="bound-lock" viewBox="-12 -12 24 24" role="img" aria-label="Locked write">
          <LockMark at={LOCK_AT} />
        </svg>
        <span className="mono" data-bound-tool={write.tool}>
          {write.tool}
        </span>
      </span>
    )}
  </div>
)
