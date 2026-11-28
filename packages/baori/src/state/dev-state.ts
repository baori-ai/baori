/**
 * The state file while baori dev runs (I13): dev stamps its liveness in .baori/state.json and refreshes it every 30
 * seconds, so the band and the receipt can tell a running dev from a stale file. Local only, no network.
 */
import { basename } from 'node:path'

import type { BaoriState } from '@baori/contract'

import { currentBootId } from './boot-id.js'
import { PhaseIFileError } from './state-error.js'
import { createStateWriter, startHeartbeat, type Timers } from './state-file.js'

/** The project name the state file carries: the folder name in the shape the contract takes, or app. */
export function stateNameOf(root: string): string {
  const name = basename(root)
    .toLowerCase()
    .replaceAll(/[^a-z0-9_.-]/gu, '-')
    .replace(/^[^a-z]+/u, '')
    .slice(0, 63)
  return name === '' ? 'app' : name
}

const freshState = (root: string, at: Date): BaoriState => ({
  schema_version: '1.0.0',
  doc_type: 'baori.state',
  source: 'baori',
  as_of: at.toISOString(),
  project: { name: stateNameOf(root) },
  alive: [],
  chapter: 'see',
  waiting: [],
})

/** What dev's state needs: the project root, where a failed refresh is told, and a test's clock and timers. */
export interface DevStateParts {
  readonly root: string
  readonly say: (line: string) => void
  readonly clock?: () => Date
  readonly pid?: number
  readonly timers?: Timers
}

/** Stamps dev's liveness now, keeping a state file already there, then refreshes it until the returned stop. */
export async function startDevState(parts: DevStateParts): Promise<() => void> {
  const { root, say } = parts
  const clock = parts.clock ?? ((): Date => new Date())
  const onError = (error: unknown): void => {
    say(
      `The state file was not refreshed: ${error instanceof Error ? error.message : String(error)}`,
    )
  }
  const writer = createStateWriter({
    pid: parts.pid ?? process.pid,
    bootId: currentBootId(),
    clock,
  })
  try {
    await writer.heartbeat(root, clock())
  } catch (error) {
    if (!(error instanceof PhaseIFileError)) throw error
    await writer.write(root, freshState(root, clock()))
  }
  return startHeartbeat(writer, { root, clock, onError }, parts.timers)
}
