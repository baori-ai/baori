import type { ReactElement } from 'react'

import { linePath, type LineState } from '../../diagram/edges.js'
import type { GraphStub } from '../../diagram/plan-graph.js'
import { LockMark } from './LockMark.js'
import { Pulse } from './Pulse.js'

export interface StubLineProps {
  readonly stub: GraphStub
  readonly state: LineState
}

export const StubLine = ({ stub, state }: StubLineProps): ReactElement => (
  <g
    className={`edge edge-${stub.kind} stub line-${state}`}
    data-edge={stub.id}
    data-line={state}
    data-stub={stub.label}
    data-from={stub.from}
  >
    {state === 'draft' ? <title>draft</title> : null}
    <path className="line" d={linePath(stub.points)} />
    {state === 'flowing' ? <Pulse points={stub.points} /> : null}
    {stub.lock ? <LockMark at={stub.end} /> : null}
    <foreignObject
      x={stub.words.x}
      y={stub.words.y}
      width={stub.words.width}
      height={stub.words.height}
    >
      <div className="end stub-words">
        <span className="end-word">{stub.word}</span>
        <span className="end-label">{stub.label}</span>
        {state === 'draft' ? <span className="end-draft">draft</span> : null}
      </div>
    </foreignObject>
  </g>
)
