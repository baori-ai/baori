import type { ReactElement } from 'react'

import type { Point } from '../../diagram/layout.js'

export interface LockMarkProps {
  readonly at: Point
}

export const LockMark = ({ at }: LockMarkProps): ReactElement => (
  <g className="lock" transform={`translate(${String(at.x)} ${String(at.y)})`}>
    <title>The guard checks a permission here</title>
    <circle className="lock-back" r="11" />
    <path className="lock-loop" d="M -3.5 -1 V -3.5 A 3.5 3.5 0 0 1 3.5 -3.5 V -1" />
    <rect className="lock-body" data-lock="body" x="-5" y="-1" width="10" height="7" rx="1.5" />
  </g>
)
