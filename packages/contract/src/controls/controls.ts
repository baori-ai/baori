import { schemas } from '../schemas.js'
import { run, validator, type Checked } from '../validate.js'
import type * as T from '../types.js'

export type {
  Control,
  ControlAction,
  ControlRecord,
  ControlRun,
  Controls,
  ControlState,
  ControlTable,
  RunStatus,
} from '../types.js'

export { controlTable } from './table.js'

/** The run statuses the guard keeps, from the runStatus enum of controls.json. */
export const runStatuses: readonly T.RunStatus[] = [
  'running',
  'waiting',
  'parked',
  'queued',
  'held',
  'completed',
  'stopped',
  'failed',
  'skipped',
]

const controlsAnswer = validator<T.Controls>(schemas.controls)

/** Checks an answer of GET /api/controls against controls.json. */
export function checkControls(value: unknown): Checked<T.Controls> {
  return run(controlsAnswer, value)
}
