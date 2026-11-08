import type { Point } from '../../layout.js'
import { tidy, type Route } from './places.js'

const CUBE = 3
const OVERSHOOT = 1.70158 * 1.2

export const clamp01 = (value: number): number => Math.min(1, Math.max(0, value))

export const mix = (from: number, to: number, share: number): number => from + (to - from) * share

/** Slow in and slow out along a line, the curve of --ease-drop. */
export const ease = (x: number): number => (x < 0.5 ? 4 * x ** CUBE : 1 - (-2 * x + 2) ** CUBE / 2)

/** How fast the eased progress moves at x, from 0 at rest to 1 at full speed. */
export const speed = (x: number): number => (x < 0.5 ? 12 * x * x : 3 * (-2 * x + 2) ** 2) / 3

/** A small overshoot when something lands, the curve of --ease-land. */
export const landing = (x: number): number =>
  1 + (OVERSHOOT + 1) * (x - 1) ** CUBE + OVERSHOOT * (x - 1) ** 2

export interface Placed extends Point {
  readonly heading: number
}

interface Segment {
  readonly from: Point
  readonly to: Point
  readonly length: number
}

const ORIGIN: Point = { x: 0, y: 0 }

const segmentsOf = (route: Route): readonly Segment[] => {
  const [first, ...rest] = tidy(route)
  let from = first ?? ORIGIN
  return rest.map((to) => {
    const segment = { from, to, length: Math.hypot(to.x - from.x, to.y - from.y) }
    from = to
    return segment
  })
}

const placeOn = ({ from, to, length }: Segment, along: number): Placed => ({
  x: mix(from.x, to.x, along / length),
  y: mix(from.y, to.y, along / length),
  heading: Math.atan2(to.y - from.y, to.x - from.x),
})

/** The point a share of the way along a route, with the heading there in radians. */
export const pointAlong = (route: Route, share: number): Placed => {
  const segments = segmentsOf(route)
  let left = clamp01(share) * segments.reduce((sum, { length }) => sum + length, 0)
  for (const segment of segments) {
    if (left <= segment.length) return placeOn(segment, left)
    left -= segment.length
  }
  const end = segments.at(-1)
  return end === undefined ? { ...(route[0] ?? ORIGIN), heading: 0 } : placeOn(end, end.length)
}
