/** A folder for this user alone: a real folder and no link, owned by the user, closed to everyone else. */
import { lstatSync, mkdirSync } from 'node:fs'

/** The number of this user, or nothing on a system without one. */
const uid = (): number | undefined => process.getuid?.()

/** True when a path is a real folder of this user without any of these rights for others. */
export function isOwnFolder(folder: string, closedTo = 0o077): boolean {
  try {
    const stats = lstatSync(folder)
    const mine = uid() === undefined || stats.uid === uid()
    return stats.isDirectory() && mine && (stats.mode & closedTo) === 0
  } catch {
    return false
  }
}

/** Makes the folder when it is not there, and says whether it is this user's alone. */
export function makeOwnFolder(folder: string): boolean {
  try {
    mkdirSync(folder, { recursive: true, mode: 0o700 })
  } catch {
    return false
  }
  return isOwnFolder(folder)
}
