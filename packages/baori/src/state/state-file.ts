/**
 * .baori/state.json (I13): Baori's state for the band, written atomically (temp file, then rename) and checked
 * against the state schema at every write. The heartbeat refreshes this process's own liveness entry, offline.
 */
import { mkdir, readFile, rename, rm, writeFile } from 'node:fs/promises'
import { dirname, join } from 'node:path'

import { checkBaoriState } from '@baori/contract'

import { PhaseIFileError } from './state-error.js'
import type { BaoriState, StateWriter } from '../seams/ai-first.js'

/** The writer refreshes at this fixed interval. */
const HEARTBEAT_INTERVAL_MS = 30_000
/** A heartbeat counts for this long after it was written: under 2 minutes, so a reader's threshold is the same. */
export const HEARTBEAT_EXPIRY_MS = 90_000
export const statePath: string = join('.baori', 'state.json')

/** Who the writer is: its process, its boot and the clock. */
export interface StateWriterParts {
  readonly pid: number
  readonly bootId: string
  readonly clock: () => Date
  readonly process?: 'dev' | 'build' | 'release'
}

type Alive = BaoriState['alive'][number]

const entryOf = (parts: StateWriterParts, at: Date): Alive => ({
  process: parts.process ?? 'dev',
  pid: parts.pid,
  boot_id: parts.bootId,
  written_at: at.toISOString(),
  expires_at: new Date(at.getTime() + HEARTBEAT_EXPIRY_MS).toISOString(),
})

const stamped = (parts: StateWriterParts, state: BaoriState, at: Date): BaoriState => ({
  ...state,
  as_of: at.toISOString(),
  alive: [...state.alive.filter((one) => one.pid !== parts.pid), entryOf(parts, at)],
})

async function save(root: string, state: BaoriState): Promise<void> {
  const checked = checkBaoriState(state)
  if (!checked.ok) {
    const first = checked.problems[0]
    throw new PhaseIFileError(
      'state-invalid',
      `The state file was not written: ${first?.path ?? ''} ${first?.message ?? 'is not valid'}.`,
      'Fix that field and write the state again.',
    )
  }
  const file = join(root, statePath)
  const temp = `${file}.${String(process.pid)}.tmp`
  await mkdir(dirname(file), { recursive: true })
  try {
    await writeFile(temp, `${JSON.stringify(state, null, 2)}\n`, { mode: 0o600 })
    await rename(temp, file)
  } catch (error) {
    await rm(temp, { force: true })
    throw error
  }
}

async function current(root: string): Promise<BaoriState> {
  const read = await readFile(join(root, statePath), 'utf8')
    .then((text) => JSON.parse(text) as unknown)
    .catch(() => undefined)
  const checked = checkBaoriState(read)
  if (checked.ok) return checked.value
  throw new PhaseIFileError(
    'state-missing',
    'There is no valid .baori/state.json to refresh.',
    'Write the state first, then start the heartbeat.',
  )
}

/** The state writer: write stamps this process's liveness; heartbeat refreshes it from the file already there. */
export function createStateWriter(parts: StateWriterParts): StateWriter {
  return {
    write: (root, state) => save(root, stamped(parts, state, parts.clock())),
    heartbeat: async (root, at) => save(root, stamped(parts, await current(root), at)),
  }
}

/** Timers a heartbeat loop runs on; tests pass fakes. */
export interface Timers {
  readonly every: (run: () => void, ms: number) => unknown
  readonly stop: (handle: unknown) => void
}

const realTimers: Timers = {
  every: (run, ms) => {
    const handle = setInterval(run, ms)
    handle.unref()
    return handle
  },
  stop: (handle) => {
    clearInterval(handle as NodeJS.Timeout)
  },
}

/** What a heartbeat loop refreshes, and what it does with a failed refresh. */
export interface HeartbeatParts {
  readonly root: string
  readonly clock: () => Date
  readonly onError: (error: unknown) => void
}

/** Refreshes the heartbeat on a fixed interval until the returned function is called. Local only, no network. */
export function startHeartbeat(
  writer: StateWriter,
  beat: HeartbeatParts,
  timers: Timers = realTimers,
): () => void {
  const handle = timers.every(() => {
    writer.heartbeat(beat.root, beat.clock()).catch(beat.onError)
  }, HEARTBEAT_INTERVAL_MS)
  return () => {
    timers.stop(handle)
  }
}
