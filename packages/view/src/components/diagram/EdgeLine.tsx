import type { ReactElement } from 'react'

import { linePath, lockPoint, type LineState } from '../../diagram/edges.js'
import type { GraphEdge } from '../../diagram/plan-graph.js'
import { LockMark } from './LockMark.js'
import { Pulse } from './Pulse.js'

export interface EdgeLineProps {
  readonly edge: GraphEdge
  readonly state: LineState
  readonly marks: boolean
}

export const EdgeLine = ({ edge, state, marks }: EdgeLineProps): ReactElement => (
  <g className={`edge edge-${edge.kind} line-${state}`} data-edge={edge.id} data-line={state}>
    {state === 'draft' ? <title>draft</title> : null}
    <path className="line" d={linePath(edge.points)} />
    {state === 'flowing' ? <Pulse points={edge.points} /> : null}
    {edge.lock && marks ? <LockMark at={lockPoint(edge)} /> : null}
  </g>
)
