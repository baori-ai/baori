import { listPaqadNames, readPaqadFile } from './files.js'
import { isObject, parseJson, toDate } from './text.js'

/** A heartbeat older than this is a session that is no longer running (READER-RULES). */
const LIVE_WITHIN_MS = 120_000

const HUD = ['session', 'hud'] as const

/**
 * The ids of the sessions whose heartbeat says they are alive. Paqad's host and boot ids are its own, so
 * only the age counts here: a session that died inside the 120 seconds still reads as live until they pass.
 */
export async function liveSessions(root: string, now: Date): Promise<readonly string[]> {
  const names = (await listPaqadNames(root, ...HUD)).filter((name) => name.endsWith('.live'))
  const alive: string[] = []
  for (const name of names) {
    const file = await readPaqadFile(root, ...HUD, name)
    if (file.status !== 'ok') continue
    const beat = parseJson(file.text)
    if (!isObject(beat) || beat.schema !== 'paqad.heartbeat/1') continue
    const written = toDate(beat.written_at)
    if (written === null) continue
    if (Math.abs(now.getTime() - written.getTime()) < LIVE_WITHIN_MS)
      alive.push(name.slice(0, -'.live'.length))
  }
  return alive
}
