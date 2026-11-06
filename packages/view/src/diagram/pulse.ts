import type { Point } from './layout.js'

export interface PulseFrame {
  readonly offset: number
  readonly transform: string
}

const distance = (a: Point, b: Point): number => Math.hypot(b.x - a.x, b.y - a.y)

const translate = ({ x, y }: Point): string => `translate(${String(x)}px, ${String(y)}px)`

export function pulseFrames(points: readonly Point[]): readonly PulseFrame[] {
  const spans = points.slice(1).map((point, at) => distance(points[at] ?? point, point))
  const total = spans.reduce((sum, span) => sum + span, 0)
  let walked = 0
  return points.map((point, at) => {
    walked += at === 0 ? 0 : (spans[at - 1] ?? 0)
    return { offset: total === 0 ? 0 : walked / total, transform: translate(point) }
  })
}

export function pointAlong(points: readonly Point[], back: number): Point {
  const last = points.at(-1) ?? { x: 0, y: 0 }
  const before = points.at(-2) ?? last
  const span = distance(before, last)
  if (span === 0) return last
  const part = Math.min(1, back / span)
  return { x: last.x + (before.x - last.x) * part, y: last.y + (before.y - last.y) * part }
}
