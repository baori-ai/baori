import type { Step } from '@baori/contract'

import { grouped, joined } from '../plan-lookup.js'
import type { RunState, StepStatus } from '../run-state.js'

/** A step's square in the Run history drawer. */
type SquareState = 'done' | 'not needed' | 'waiting' | 'failed' | 'not reached'

export interface Square {
  readonly number: number
  readonly path: string
  readonly title: string
  readonly state: SquareState
}

const STATES: Readonly<Record<StepStatus, SquareState>> = {
  done: 'done',
  skipped: 'not needed',
  running: 'waiting',
  waiting: 'waiting',
  parked: 'waiting',
  failed: 'failed',
  stopped: 'failed',
  unknown: 'not reached',
}

const pathsOf = (steps: readonly Step[], prefix = ''): readonly [string, string][] =>
  steps.flatMap((step) => {
    const path = joined(prefix, step.id)
    const inner = grouped(step)
    return inner === undefined
      ? [[path, step.title ?? step.id] as [string, string]]
      : pathsOf(inner, path)
  })

/**
 * One square per numbered step, in reading order, from the plan and one events read of the run. Without the plan the
 * squares are the steps the run reached, in the order they started.
 */
export const stepSquares = (
  steps: readonly Step[] | undefined,
  run: RunState,
): readonly Square[] => {
  const pairs =
    steps === undefined
      ? Object.values(run.steps).map((step): [string, string] => [step.path, step.title ?? step.id])
      : pathsOf(steps)
  return pairs.map(([path, title], at) => {
    const status = run.steps[path]?.status
    return {
      number: at + 1,
      path,
      title,
      state: status === undefined ? 'not reached' : STATES[status],
    }
  })
}
