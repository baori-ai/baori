import type { Point } from '../layout.js'
import type { GraphNode } from '../plan-graph.js'

/** How far a block moved when it was set in its row. */
interface Moved {
  readonly dx: number
  readonly dy: number
}

/** A line inside one block, moved with it. */
export const shifted = (points: readonly Point[], by: Moved | undefined): readonly Point[] =>
  by === undefined ? points : points.map(({ x, y }) => ({ x: x + by.dx, y: y + by.dy }))

const outletOf = ({ x, y, width, height }: GraphNode): Point => ({
  x: x + width,
  y: y + height / 2,
})

const inletOf = ({ x, y, height }: GraphNode): Point => ({ x, y: y + height / 2 })

/** Where a wrapping line turns under its row, and how far it runs out past a block before it turns. */
export interface Wrap {
  readonly turn: number
  readonly margin: number
}

/** A line between two blocks: straight along a row, or out, down under the row, back and into the next row. */
export const linkPoints = (from: GraphNode, to: GraphNode, wrap: Wrap): readonly Point[] => {
  const out = outletOf(from)
  const into = inletOf(to)
  if (into.x > out.x) {
    const middle = (out.x + into.x) / 2
    return out.y === into.y
      ? [out, into]
      : [out, { x: middle, y: out.y }, { x: middle, y: into.y }, into]
  }
  return [
    out,
    { x: out.x + wrap.margin, y: out.y },
    { x: out.x + wrap.margin, y: wrap.turn },
    { x: into.x - wrap.margin, y: wrap.turn },
    { x: into.x - wrap.margin, y: into.y },
    into,
  ]
}
