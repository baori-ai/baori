import { controlTableData } from '../types.js'
import type { ControlTable } from '../types.js'

/**
 * The B7 table, word for word, as data: each control and what it does to new runs, running work, parked runs,
 * schedules and tickets that arrive. The guard reads a byte copy of the same schema, so both show the same words. It
 * loads no schema reader, so the living view takes it from `@baori/contract/controls`.
 */
export const controlTable: ControlTable = controlTableData
