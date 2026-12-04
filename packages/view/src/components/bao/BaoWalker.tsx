import type { ReactElement } from 'react'

import type { PlanGraph } from '../../diagram/plan-graph.js'
import { useBao } from '../../hooks/use-bao.js'
import type { Reel } from '../../hooks/use-story.js'
import { BaoFigure } from './BaoFigure.js'
import { BaoMarks } from './BaoMarks.js'

export interface BaoWalkerProps {
  readonly graph: PlanGraph
  readonly reel: Reel
  readonly camera: number
  readonly tone: string
  /** Whether the story plays: the frame loop runs only then. */
  readonly playing: boolean
}

/**
 * Bao walking the plan: the one figure on the stage, never split, carrying the ticket's marks. He is decorative, so
 * hidden from assistive technology; the caption and the step rail say what happens. The layer carries this run's
 * personality draw once, as words, so a replay and a saved story file can be seen to draw the same.
 */
export const BaoWalker = ({ graph, reel, camera, tone, playing }: BaoWalkerProps): ReactElement => {
  const { hold, personality } = useBao({ graph, reel, camera, playing })
  return (
    <g
      className={`bao-layer tone-${tone}`}
      aria-hidden="true"
      data-dots="1"
      data-bao-layer="yes"
      data-personality={personality}
      ref={hold('layer')}
    >
      <g className="bao-walker" data-dot="0" data-bao-walker="yes" ref={hold('root')}>
        <BaoFigure pose="idle" hold={hold} />
        <BaoMarks hold={hold} />
      </g>
    </g>
  )
}
