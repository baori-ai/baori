import { spawnSync } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { connectionsFile, storeFile } from '../build/config-files.js'
import { meaningOffReason } from '../../store/knowledge-meaning.js'
import { buildGuard } from '../guard-process.js'
import { refuseUnstarted } from '../../errors/programs/programs.js'

/** The embedded store file, relative to the project root. */
const storeFilePath = 'storage/baori.db'

/** The memory or knowledge driver a store gives, and why it does not search by meaning. */
interface DriverLine {
  readonly driver: string
  readonly durable: boolean
  readonly meaning: boolean
  readonly meaningOff?: string
}

/** The one JSON line `guard store` prints: the store's kind, where it is, its schema version and health. */
export interface StoreLine {
  readonly kind: string
  readonly at: string
  readonly version: number
  readonly current: number
  readonly ok: boolean
  readonly reason?: string
  readonly memory?: DriverLine
  readonly knowledge?: DriverLine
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

/** The kind of a store line whose store could not be read. */
const NOT_READ = 'not read'

/**
 * What a fakes run keeps, so doctor never says a store holds what only this session does, and the store this project
 * keeps it in on live mode. It names no store when that one was not read.
 */
const fakesKept = ({ kind }: StoreLine): string =>
  'fakes: kept for this dev session only' +
  (kind === NOT_READ ? '' : `; live mode keeps it in the ${kind} store`)

/** The memory and knowledge rows on fakes: the one thing true of both. */
function fakesRows(line: StoreLine): string[] {
  const kept = `○ ${fakesKept(line)}`
  return [
    ...(line.memory === undefined ? [] : ['Memory:', kept]),
    ...(line.knowledge === undefined ? [] : ['Knowledge:', kept]),
  ]
}

/** The memory and knowledge rows under the store: where each keeps what it holds, and whether search is by meaning. */
export function driverRows(line: StoreLine, mode: 'fakes' | 'live' = 'live'): string[] {
  if (mode === 'fakes') return fakesRows(line)
  const rows: string[] = []
  if (line.memory !== undefined) {
    const kept = line.memory.durable ? 'kept across a restart' : 'not kept across a restart'
    rows.push('Memory:', `${line.memory.durable ? '●' : '○'} ${line.memory.driver}: ${kept}`)
  }
  if (line.knowledge !== undefined) {
    const { driver, meaning, meaningOff } = line.knowledge
    const search = meaning
      ? 'searches by words and by meaning'
      : `searches by words; by meaning is off: ${meaningOff ?? meaningOffReason}`
    rows.push('Knowledge:', `${meaning ? '●' : '○'} ${driver}: ${search}`)
  }
  return rows
}

/** The red line doctor shows when guard store gives no line, with the reason it gave. */
export const unreadStore = (reason: string): StoreLine => ({
  kind: NOT_READ,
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
    refuseUnstarted(binary, run)
    if (run.status !== 0) return unreadStore(failureOf(run.stderr, run.status))
    return JSON.parse(run.stdout) as StoreLine
  } catch (error) {
    return unreadStore(failureOf(error instanceof Error ? error.message : String(error), null))
  } finally {
    rmSync(scratch, { recursive: true, force: true })
  }
}
