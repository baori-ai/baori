import type { ReactElement } from 'react'

import type { BaoHold } from '../../hooks/story/bao-paint.js'

export interface BaoEyeSetsProps {
  readonly hold: BaoHold
}

/** The two eyes' centres across Bao's face. */
const CENTRES = [-7, 7] as const

/** Bar eyes (open, wide awake, and the AI step's pair): offset from the centre, top, width, height, corner. */
const BARS = {
  open: [2.6, -20.5, 5.2, 9.5, 2],
  wide: [3.1, -22, 6.2, 12, 2.4],
  spin: [2.6, -20.5, 5.2, 9.5, 2],
} as const

/** Asleep and glad eyes: a curved line each, by where it starts and its curve. */
const LINES = {
  nap: (x: number) => `M ${String(x - 3.4)} -15 q 3.4 2.6 6.8 0`,
  happy: (x: number) => `M ${String(x - 3.6)} -13.5 q 3.6 -6.5 7.2 0`,
} as const

/** Only the spinning pair moves eye by eye; the other sets move as one. */
const eyeOf = (name: string, x: number): 'eyeLeft' | 'eyeRight' | undefined => {
  if (name !== 'spin') return undefined
  return x < 0 ? 'eyeLeft' : 'eyeRight'
}

/**
 * Every set of Bao's eyes on the stage, each kept for the frame loop, which shows one set at a time by its opacity:
 * open, wide awake, asleep, glad, and the AI step's pair that circles while it thinks.
 */
export const BaoEyeSets = ({ hold }: BaoEyeSetsProps): ReactElement => (
  <>
    {Object.entries(BARS).map(([name, [dx, y, width, height, rx]]) => (
      <g
        key={name}
        className={name === 'open' ? 'bao-eyes' : 'bao-eyes is-hidden'}
        data-bao-eyes={name}
        ref={hold(name as keyof typeof BARS)}
      >
        {CENTRES.map((x) => {
          const eye = eyeOf(name, x)
          return (
            <rect
              key={x}
              className="bao-eye"
              x={x - dx}
              y={y}
              width={width}
              height={height}
              rx={rx}
              ref={eye === undefined ? undefined : hold(eye)}
            />
          )
        })}
      </g>
    ))}
    {Object.entries(LINES).map(([name, line]) => (
      <g
        key={name}
        className="bao-eyes is-hidden"
        data-bao-eyes={name}
        ref={hold(name as keyof typeof LINES)}
      >
        {CENTRES.map((x) => (
          <path key={x} className="bao-eye-line" d={line(x)} />
        ))}
      </g>
    ))}
  </>
)
