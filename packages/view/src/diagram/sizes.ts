import type { Step } from '@baori/contract'

export const GRID = 64

const of = (parts: number): number => (GRID * parts) / 8

export const SIZES = {
  step: { width: of(19), height: of(12) },
  approval: { width: of(23), height: of(15) },
  gate: { width: of(20), height: of(12) },
  small: { width: of(13), height: of(12) },
  entry: { width: of(10), height: of(6) },
  output: { width: of(11), height: of(6) },
  tool: { width: of(18), height: of(6) },
} as const

export const GAPS = {
  rank: of(4),
  node: of(2),
  lane: of(1),
  frame: of(2),
  label: of(4),
  column: of(4),
  row: of(1),
  corner: of(1),
  lock: of(4),
  stubDrop: of(3),
  stubIn: of(1),
  stubRun: of(2),
} as const

/** The size of the box a step is drawn in. */
export const sizeOf = (step: Step): { width: number; height: number } => {
  if (step.kind === 'approval') return SIZES.approval
  if (step.kind === 'gate') return SIZES.gate
  return step.kind === 'wait' || step.kind === 'waitFor' ? SIZES.small : SIZES.step
}
