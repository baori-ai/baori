export const GRID = 64

const of = (parts: number): number => (GRID * parts) / 8

export const SIZES = {
  step: { width: of(22), height: of(11) },
  approval: { width: of(24), height: of(13) },
  gate: { width: of(20), height: of(11) },
  small: { width: of(16), height: of(9) },
  entry: { width: of(10), height: of(7) },
  output: { width: of(12), height: of(7) },
  tool: { width: of(22), height: of(7) },
} as const

export const GAPS = {
  rank: of(5),
  node: of(2),
  lane: of(1),
  frame: of(2),
  label: of(4),
  column: of(6),
  row: of(1),
  gutter: of(1),
  corner: of(1),
  lock: of(4),
} as const
