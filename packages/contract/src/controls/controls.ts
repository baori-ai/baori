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

interface TableDef {
  $defs: { controlTable: { const: T.ControlTable } }
}

/**
 * The B7 table, word for word, as data: each control and what it does to new runs, running work, parked runs,
 * schedules and tickets that arrive. The guard reads a byte copy of the same schema, so both show the same words.
 */
export const controlTable: T.ControlTable = (schemas.controls as unknown as TableDef).$defs
  .controlTable.const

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
