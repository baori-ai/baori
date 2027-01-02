/**
 * The marks the scrub hook leaves (issue 196): one empty file per session, renewed each time the hook reads a message
 * of that session. They are in ~/.baori, where a command in the sandbox of the host cannot write, in a folder for this
 * user alone. The name of a mark is a digest of the session id, and nothing of a message is kept. A mark says that the
 * hook read a message of the session at that time, and no more.
 */
import { createHash } from 'node:crypto'
import {
  closeSync,
  constants,
  futimesSync,
  lstatSync,
  openSync,
  readdirSync,
  unlinkSync,
} from 'node:fs'
import { userInfo } from 'node:os'
import { dirname, join } from 'node:path'

import { isOwnFolder, makeOwnFolder } from './own-folder.js'

/** When the hook last read a message of a session, and the mark that it now did. */
export interface SessionMarks {
  readAt(sessionId: string): Date | undefined
  /** Renews the mark of a session and removes marks over a day old. It never throws. */
  renew(sessionId: string, now: Date): void
}

const day = 24 * 60 * 60 * 1000
const markName = /^[0-9a-f]{64}$/u
const othersWrite = 0o022

/** The folder of the marks, by the home folder in the user record of the system: HOME can be set by a project. */
export const marksFolder = (): string => join(userInfo().homedir, '.baori', 'scrub-marks')

/** Runs work whose failure changes nothing for the message. */
function quietly(work: () => void): void {
  try {
    work()
  } catch {
    return
  }
}

/** Makes or renews a mark. It follows no link, and never waits on a file that is a pipe. */
function touch(file: string, now: Date): void {
  const { O_CREAT, O_WRONLY, O_NOFOLLOW, O_NONBLOCK } = constants
  const mark = openSync(file, O_CREAT | O_WRONLY | O_NOFOLLOW | O_NONBLOCK, 0o600)
  try {
    futimesSync(mark, now, now)
  } finally {
    closeSync(mark)
  }
}

/** Removes the marks of a folder that are over a day old, each on its own. */
function removeOld(folder: string, now: Date): void {
  for (const name of readdirSync(folder).filter((one) => markName.test(one)))
    quietly(() => {
      const file = join(folder, name)
      if (now.getTime() - lstatSync(file).mtimeMs > day) unlinkSync(file)
    })
}

/** The marks in a folder: ~/.baori/scrub-marks, unless a test gives its own. */
export function fileSessionMarks(folderOf: () => string = marksFolder): SessionMarks {
  const markOf = (folder: string, sessionId: string): string =>
    join(folder, createHash('sha256').update(sessionId).digest('hex'))
  const closed = (folder: string): boolean =>
    isOwnFolder(dirname(folder), othersWrite) && isOwnFolder(folder)
  return {
    readAt(sessionId) {
      try {
        const folder = folderOf()
        const mark = closed(folder) ? lstatSync(markOf(folder, sessionId)) : undefined
        if (mark?.isFile() !== true || mark.size !== 0) return undefined
        return new Date(Math.floor(mark.mtimeMs))
      } catch {
        return undefined
      }
    },
    renew(sessionId, now) {
      quietly(() => {
        const folder = folderOf()
        if (sessionId === '' || !makeOwnFolder(folder) || !closed(folder)) return
        quietly(() => {
          touch(markOf(folder, sessionId), now)
        })
        removeOld(folder, now)
      })
    },
  }
}
