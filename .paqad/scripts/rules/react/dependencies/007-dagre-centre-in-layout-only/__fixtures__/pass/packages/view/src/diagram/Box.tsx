import type { Placed } from './layout.js'

// graph.node(id).x is the centre; this file uses the placed corner instead.
export function Box({ placed }: { placed: Placed }) {
  return <rect x={placed.left} y={placed.top} width={placed.width} height={placed.height} />
}
