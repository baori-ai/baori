/**
 * Remembers, per session, that the names question was asked, so it is asked once. The markers live in a folder of
 * this user alone (0700, owned by the user, never a symlink), and a marker is created without following a link. Any
 * failure here is quiet: the blocking decision is made before the store is touched, and at worst the question is
 * asked again.
 */
import { createHash } from 'node:crypto'
import { closeSync, constants, lstatSync, openSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { makeOwnFolder } from '../../case/own-folder.js'

/** Whether the names question was asked in a session, and the mark that it now was. */
export interface AskedStore {
  asked(sessionId: string): boolean
  mark(sessionId: string): void
}

/** The default folder: one per user under the temporary folder, so two people on one machine never share it. */
const defaultFolder = (): string =>
  join(tmpdir(), `baori-scrub-asked-${String(process.getuid?.() ?? 'user')}`)

/** A store of one empty marker file per session in a folder; the file name is a digest, never the session id. */
export function fileAskedStore(folder: string = defaultFolder()): AskedStore {
  const markerOf = (sessionId: string): string =>
    join(folder, createHash('sha256').update(sessionId).digest('hex').slice(0, 32))
  return {
    asked: (sessionId) => {
      try {
        return makeOwnFolder(folder) && lstatSync(markerOf(sessionId)).isFile()
      } catch {
        return false
      }
    },
    mark(sessionId) {
      if (!makeOwnFolder(folder)) return
      const flags = constants.O_CREAT | constants.O_EXCL | constants.O_WRONLY | constants.O_NOFOLLOW
      try {
        closeSync(openSync(markerOf(sessionId), flags, 0o600))
      } catch {
        return
      }
    },
  }
}
