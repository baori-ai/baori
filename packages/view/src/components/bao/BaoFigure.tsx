import type { ReactElement } from 'react'

import type { BaoHold } from '../../hooks/story/bao-paint.js'
import { BaoEyeSets } from './BaoEyeSets.js'

/** Bao's poses: awake, asleep, glad, sitting to watch, and the AI step's spinning eyes. */
type BaoPose = 'idle' | 'nap' | 'happy' | 'sit' | 'spin'

export interface BaoFigureProps {
  readonly pose: BaoPose
  /** Where Bao stands and how it leans, as an SVG transform; the figure itself never moves on its own. */
  readonly transform?: string | undefined
  /** On the stage: keeps each moving part, and draws every set of eyes so a frame only shows one. */
  readonly hold?: BaoHold | undefined
}

const OPEN = [-9.6, 4.4] as const

/** Bao's two eyes for a pose, drawn in the figure's own frame (feet at 0, body up to -31). */
const eyesOf = (pose: BaoPose): ReactElement => {
  if (pose === 'nap' || pose === 'happy') {
    const bend = pose === 'nap' ? 'q 3.4 2.6 6.8 0' : 'q 3.6 -6.5 7.2 0'
    return (
      <>
        {OPEN.map((x) => (
          <path key={x} className="bao-eye-line" d={`M ${String(x - 0.8)} -15 ${bend}`} />
        ))}
      </>
    )
  }
  const y = pose === 'sit' ? -19 : -20.5
  return (
    <>
      {OPEN.map((x) => (
        <rect key={x} className="bao-eye" x={x} y={y} width="5.2" height="9.5" rx="2" />
      ))}
    </>
  )
}

/**
 * Bao: the logo's core with two eyes, and nothing else, so the figure means the same in every place it stands. It is
 * drawn here only; the empty states show it still and the stage moves its parts frame by frame.
 */
export const BaoFigure = ({ pose, transform, hold }: BaoFigureProps): ReactElement => (
  <g className="bao" data-bao={pose} transform={transform}>
    <ellipse className="bao-shadow" cx="0" cy="0.5" rx="16" ry="3.6" ref={hold?.('shadow')} />
    <g className={pose === 'spin' ? 'bao-core is-spinning' : 'bao-core'} ref={hold?.('core')}>
      <rect
        className="bao-body"
        x="-18"
        y={pose === 'sit' ? -28 : -31}
        width="36"
        height={pose === 'sit' ? 28 : 31}
        rx="9.5"
      />
      {hold === undefined ? eyesOf(pose) : <BaoEyeSets hold={hold} />}
    </g>
  </g>
)
