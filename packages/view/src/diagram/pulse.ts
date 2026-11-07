import type { Point } from './layout.js'

export interface PulseFrame {
  readonly offset: number
  readonly transform: string
}

const distance = (a: Point, b: Point): number => Math.hypot(b.x - a.x, b.y - a.y)

const translate = ({ x, y }: Point): string => `translate(${String(x)}px, ${String(y)}px)`

export function pulseFrames(points: readonly Point[]): readonly PulseFrame[] {
  let walked = 0
  let previous: Point | undefined
  const marks = points.map((point) => {
    walked += previous === undefined ? 0 : distance(previous, point)
    previous = point
    return { walked, point }
  })
  return marks.map((mark) => ({
    offset: walked === 0 ? 0 : mark.walked / walked,
    transform: translate(mark.point),
  }))
}

export function pointAlong(points: readonly Point[], back: number): Point {
  const last = points.at(-1) ?? { x: 0, y: 0 }
  const before = points.at(-2) ?? last
  const span = distance(before, last)
  if (span === 0) return last
  const part = Math.min(1, back / span)
  return { x: last.x + (before.x - last.x) * part, y: last.y + (before.y - last.y) * part }
}
