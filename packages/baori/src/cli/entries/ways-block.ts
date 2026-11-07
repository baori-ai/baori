import { readFileSync } from 'node:fs'
import { join } from 'node:path'

import { checkEntries, type Entries } from '@baori/contract'

import { entriesFile } from '../build/plans-folder.js'
import { waysTable } from './table.js'

const nothing =
  'Nothing is reachable from outside: no agent has a route. Add one in entries/, such as entries/agents.ts.'

/** The ways-in block of baori dev: a heading and the table, or one sentence when nothing is routed. */
export function waysBlock(entries: Entries): string[] {
  return entries.routes.length === 0
    ? [nothing]
    : ['Ways in:', ...waysTable(entries).map((line) => `  ${line}`)]
}

/** The ways in as the last build wrote them; a missing or broken file routes nothing. */
export function builtEntries(root: string): Entries {
  try {
    const checked = checkEntries(JSON.parse(readFileSync(join(root, entriesFile), 'utf8')))
    return checked.ok ? checked.value : { entries: 1, routes: [] }
  } catch {
    return { entries: 1, routes: [] }
  }
}
