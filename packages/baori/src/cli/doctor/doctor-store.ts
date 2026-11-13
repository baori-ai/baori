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
  const version =
    line.current > 0 ? `, schema ${String(line.version)} of ${String(line.current)}` : ''
  return [
    `Store:`,
    `${dot} ${state}  ${line.at} (${line.kind}${version})${line.reason === undefined ? '' : `: ${line.reason}`}`,
  ]
}

/** The red line doctor shows when guard store gives no line, with the reason it gave. */
export const unreadStore = (reason: string): StoreLine => ({
  kind: 'not read',
  at: storeFilePath,
  version: 0,
  current: 0,
  ok: false,
  reason: `guard store could not read it: ${reason}`,
})

/** The first line of what a failed guard store said, or its exit status when it said nothing. */
const failureOf = (stderr: string, status: number | null): string => {
  const first = stderr.trim().split('\n')[0] ?? ''
  return first === '' ? `it stopped with status ${String(status)}` : first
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

/**
 * Asks the guard, never the store file itself, so TypeScript never parses it: builds the guard and
 * runs guard store. When that fails, the line is red with the reason, never dropped.
 */
export async function guardStore(root: string): Promise<StoreLine> {
  const scratch = mkdtempSync(join(tmpdir(), 'baori-doctor-'))
  try {
    const binary = await buildGuard({ scratch })
    const run = spawnSync(binary, storeArgs(root), { cwd: root, encoding: 'utf8' })
    if (run.status !== 0) return unreadStore(failureOf(run.stderr, run.status))
    return JSON.parse(run.stdout) as StoreLine
  } catch (error) {
    return unreadStore(failureOf(error instanceof Error ? error.message : String(error), null))
  } finally {
    rmSync(scratch, { recursive: true, force: true })
  }
}
