/** Remembers, per session, that the names question was asked, so it is asked once. */
import { createHash } from 'node:crypto'
import { existsSync, mkdirSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

/** Whether the names question was asked in a session, and the mark that it now was. */
export interface AskedStore {
  asked(sessionId: string): boolean
  mark(sessionId: string): void
}

/** A store of one empty marker file per session in a folder; the file name is a digest, never the session id. */
export function fileAskedStore(folder: string = join(tmpdir(), 'baori-scrub-asked')): AskedStore {
  const markerOf = (sessionId: string): string =>
    join(folder, createHash('sha256').update(sessionId).digest('hex').slice(0, 32))
  return {
    asked: (sessionId) => existsSync(markerOf(sessionId)),
    mark(sessionId) {
      mkdirSync(folder, { recursive: true })
      writeFileSync(markerOf(sessionId), '')
    },
  }
}
