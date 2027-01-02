/** The one table of help: the words, the usage and the hidden reason of each registered command, by its name. */
import type { HelpEntry } from './entry.js'
import { projectEntries } from './project-entries.js'
import { serverEntries } from './server-entries.js'

export const helpTable: ReadonlyMap<string, HelpEntry> = new Map([
  ...projectEntries,
  ...serverEntries,
])
