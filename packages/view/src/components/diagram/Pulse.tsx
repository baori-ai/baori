import { useEffect, useRef, type ReactElement } from 'react'

import { durationMs } from '../../data/duration.js'
import type { Point } from '../../diagram/layout.js'
import { pulseFrames } from '../../diagram/pulse.js'

export interface PulseProps {
  readonly points: readonly Point[]
}

const REDUCED = '(prefers-reduced-motion: reduce)'

const tokenMs = (element: Element): number =>
  durationMs(getComputedStyle(element).getPropertyValue('--duration-slow'))

const middleOf = (points: readonly Point[]): Point =>
  points[Math.floor(points.length / 2)] ?? { x: 0, y: 0 }

export const Pulse = ({ points }: PulseProps): ReactElement => {
  const dot = useRef<SVGCircleElement>(null)
  useEffect(() => {
    const element = dot.current
    if (element === null || window.matchMedia(REDUCED).matches) return undefined
    const frames = pulseFrames(points).map(({ offset, transform }) => ({ offset, transform }))
    const running = element.animate(frames, {
      duration: tokenMs(element) * 2,
      iterations: Infinity,
    })
    return () => {
      running.cancel()
    }
  }, [points])
  const middle = middleOf(points)
  return (
    <g>
      <circle ref={dot} className="pulse" data-pulse="yes" r="5" />
      <g className="pulse-still" transform={`translate(${String(middle.x)} ${String(middle.y)})`}>
        <path d="M -6 -6 L 6 0 L -6 6 Z" />
      </g>
    </g>
  )
}
