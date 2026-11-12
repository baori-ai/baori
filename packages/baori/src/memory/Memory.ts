import { camelCase, sentenceCase } from '../names.js'
import type { Schema } from '../steps/types.js'

/**
 * What an agent keeps about a subject between runs: one typed record per subject, looked up
 * exactly. Name the class as a noun for what is kept, such as CustomerNotes. Where its file lives
 * shows its reach: app/memory/ for the business, app/<module>/memory/ for a module, the agent's own
 * folder for one agent.
 */
export class Memory {
  /** The package a memory class ships in; its grant name then carries the prefix: jira/customer-notes. */
  static readonly packageName: string | undefined = undefined

  readonly key: string = camelCase(this.constructor.name)
  readonly title: string = sentenceCase(this.constructor.name)
  /** The kind of subject a record is about, such as customer; none means one record for the installation. */
  readonly subject: string | undefined = undefined
  /** The record's fields. Shapes only grow: a new field is optional or has a default. */
  readonly shape: Schema | undefined = undefined
  /** One sentence saying why the memory exists, for the evidence pack. */
  readonly purpose: string | undefined = undefined
  /** How many days a record is kept after its last write; 365 by default when a field is personal. */
  readonly keepDays: number | undefined = undefined
  /** The size cap of one stored record, in KB. */
  readonly maxKb: number = 2
}
