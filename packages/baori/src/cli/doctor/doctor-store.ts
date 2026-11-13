import { spawnSync } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { connectionsFile, storeFile } from '../build/config-files.js'
import { buildGuard } from '../guard-process.js'

/** The embedded store file, relative to the project root. */
export const storeFilePath = 'storage/baori.db'

/** The one JSON line `guard store` prints: the store's kind, where it is, its schema version and health. */
export interface StoreLine {
  readonly kind: string
  readonly at: string
  readonly version: number
  readonly current: number
  readonly ok: boolean
  readonly reason?: string
}

/** Reads the store line of a project. */
export type StoreReader = (root: string) => Promise<StoreLine | undefined>

/** The store's row in the doctor's table, shown like a connection: a dot, where it is and its schema version. */
export function storeRow(line: StoreLine): string[] {
  const dot = line.ok ? '●' : '○'
  const state = line.ok ? 'green' : 'red'
  const version = `schema ${String(line.version)} of ${String(line.current)}`
  return [
    `Store:`,
    `${dot} ${state}  ${line.at} (${line.kind}, ${version})${line.reason === undefined ? '' : `: ${line.reason}`}`,
  ]
}

/** The arguments `guard store` reads a project's store with. */
export const storeArgs = (root: string): string[] => [
  'store',
  '--store',
  join(root, storeFilePath),
  '--store-config',
  join(root, storeFile),
  '--connections',
  join(root, connectionsFile),
]

/** Asks the guard, never the store file itself, so TypeScript never parses it: builds the guard and runs guard store. */
export async function guardStore(root: string): Promise<StoreLine | undefined> {
  const scratch = mkdtempSync(join(tmpdir(), 'baori-doctor-'))
  try {
    const binary = await buildGuard({ scratch })
    const run = spawnSync(binary, storeArgs(root), { cwd: root, encoding: 'utf8' })
    if (run.status !== 0) return undefined
    return JSON.parse(run.stdout) as StoreLine
  } finally {
    rmSync(scratch, { recursive: true, force: true })
  }
}
