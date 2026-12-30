import { existsSync, readdirSync, statSync } from 'node:fs'
import { join } from 'node:path'

const everyMs = 500
const tries = 5

/** One file as a watch sees it: its name, time and size. */
export const stamp = (file: string, name: string): string => {
  const { mtimeMs, size } = statSync(file)
  return `${name}:${String(mtimeMs)}:${String(size)}`
}

/**
 * The direct .json files of the plans folder by name, time and size, so a file replaced with equal bytes still counts,
 * and entries.json beside it, so a change to the ways in alone lands too.
 */
export function plansFingerprint(folder: string): string {
  try {
    const entries = join(folder, '..', 'entries.json')
    const routes = existsSync(entries) ? [stamp(entries, 'entries.json')] : []
    return [
      ...routes,
      ...readdirSync(folder)
        .filter((name) => name.endsWith('.json') && !name.startsWith('.'))
        .sort()
        .map((name) => stamp(join(folder, name), name)),
    ].join('\n')
  } catch {
    return ''
  }
}

/** Says when a new set has landed: only once two reads agree, so a whole-project build is one set. */
export function landingOf(read: () => string, baseline: string = read()): () => boolean {
  let settled = baseline
  let seen: string | undefined
  return () => {
    const now = read()
    if (now === settled) {
      seen = undefined
      return false
    }
    if (now !== seen) {
      seen = now
      return false
    }
    settled = now
    seen = undefined
    return true
  }
}

/** What dev does on each read: 'again' asks the next tick to try the same set, and the last try may not ask. */
export interface LandedWork {
  /** Runs before each read, so what it writes can land. One that throws leaves the tick to the next one. */
  readonly before?: () => Promise<void>
  readonly landed: () => boolean
  readonly onLanded: (lastTry: boolean) => Promise<'done' | 'again'>
  readonly afterTick: () => Promise<void>
}

/** One tick at a time: a tick still running makes the next one wait its turn. */
export function tickerOf(work: LandedWork): () => Promise<void> {
  let again = false
  let tried = 0
  let running: Promise<void> | undefined
  const tick = async (): Promise<void> => {
    await work.before?.()
    const landed = work.landed()
    if (landed) tried = 0
    if (landed || again) {
      tried += 1
      again = (await work.onLanded(tried === tries)) === 'again'
    }
    await work.afterTick()
  }
  return () => {
    running ??= tick().finally(() => {
      running = undefined
    })
    return running
  }
}

/** Runs the ticks on a timer until stopped, and a stop waits for the tick under way. */
export function watchLanded(
  work: LandedWork,
  onError: (error: unknown) => void,
): () => Promise<void> {
  const tick = tickerOf(work)
  let last: Promise<void> = Promise.resolve()
  const timer = setInterval(() => {
    last = tick().catch(onError)
  }, everyMs)
  timer.unref()
  return async () => {
    clearInterval(timer)
    await last
  }
}
