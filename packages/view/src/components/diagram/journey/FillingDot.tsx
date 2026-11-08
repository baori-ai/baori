import { useId, type ReactElement } from 'react'

import type { PlanGraph } from '../../../diagram/plan-graph.js'
import { useDot } from '../../../hooks/use-dot.js'
import type { Reel } from '../../../hooks/use-story.js'
import { DotGlass } from './DotGlass.js'

export interface FillingDotProps {
  readonly graph: PlanGraph
  readonly reel: Reel
  readonly camera: number
  readonly tone: string
}

export const FillingDot = ({ graph, reel, camera, tone }: FillingDotProps): ReactElement => {
  const parts = useDot(graph, reel, camera)
  const id = useId()
  return (
    <g
      className={`dot-layer tone-${tone}`}
      aria-hidden="true"
      data-dots={parts.count}
      ref={parts.hold('layers', 0)}
    >
      {Array.from({ length: parts.count }, (_, at) => (
        <g key={at}>
          <g className="dot-ripple" ref={parts.hold('ripples', at)}>
            <circle r="7" />
          </g>
          <DotGlass hold={parts.hold} at={at} clip={`${id}-water-${String(at)}`} />
        </g>
      ))}
    </g>
  )
}
