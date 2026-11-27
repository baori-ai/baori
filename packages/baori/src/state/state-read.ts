/**
 * Reading .baori/state.json (I13). A pid counts only when that process exists on this boot and the entry has not
 * expired; a copy that git tracks is ignored, because it came from someone else's machine.
 */
import { execFile } from 'node:child_process'
import { readFile } from 'node:fs/promises'
import { join } from 'node:path'
import { promisify } from 'node:util'

import { readBaoriState } from '@baori/contract'

import { statePath } from './state-file.js'
import type { BaoriState, StateReader } from '../seams/ai-first.js'

const run = promisify(execFile)

/** What the reader asks the machine; tests pass fakes. */
export interface StateReaderParts {
  readonly pidAlive?: (pid: number) => boolean
  readonly isTracked?: (root: string) => Promise<boolean>
}

const processExists = (pid: number): boolean => {
  try {
    process.kill(pid, 0)
    return true
  } catch (error) {
    return (error as NodeJS.ErrnoException).code === 'EPERM'
  }
}

/** True when git tracks the state file in this folder; any git failure (no repo, no git) reads as not tracked. */
async function gitTracks(root: string): Promise<boolean> {
  try {
    await run('git', ['ls-files', '--error-unmatch', '--', statePath], { cwd: root })
    return true
  } catch {
    return false
  }
}

/** The state reader: null for no file, a bad file or a tracked copy; otherwise the state with only live entries. */
export function createStateReader(parts: StateReaderParts = {}): StateReader {
  const alive = parts.pidAlive ?? processExists
  const tracked = parts.isTracked ?? gitTracks
  return {
    async read(root: string, now: Date, bootId: string): Promise<BaoriState | null> {
      let text: string
      try {
        text = await readFile(join(root, statePath), 'utf8')
      } catch {
        return null
      }
      if (await tracked(root)) return null
      let checked
      try {
        checked = readBaoriState(JSON.parse(text))
      } catch {
        return null
      }
      if (!checked.ok) return null
      const live = checked.value.alive.filter(
        (one) =>
          one.boot_id === bootId && Date.parse(one.expires_at) > now.getTime() && alive(one.pid),
      )
      return { ...checked.value, alive: live }
    },
  }
}

/** fresh: a live heartbeat; stale: a file whose heartbeats are all dead or expired; absent: nothing readable. */
export type HeartbeatStatus = 'fresh' | 'stale' | 'absent'

/** Reads the heartbeat against an injected clock. Local files only: nothing here touches the network. */
export async function heartbeatStatus(
  reader: StateReader,
  where: { readonly root: string; readonly now: Date; readonly bootId: string },
): Promise<HeartbeatStatus> {
  const state = await reader.read(where.root, where.now, where.bootId)
  if (state === null) return 'absent'
  return state.alive.length > 0 ? 'fresh' : 'stale'
}
