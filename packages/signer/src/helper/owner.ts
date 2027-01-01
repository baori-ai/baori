/**
 * Who can change the installed presence helper. The fixed location is the administrator's: a helper file, or any folder
 * on the way to it, that another user owns or can write could be swapped for a program that answers in its place.
 */
import type { Stats } from 'node:fs'
import { stat } from 'node:fs/promises'
import { dirname } from 'node:path'

import type { Laptop } from '../places.ts'

const othersWrite = 0o022
const sticky = 0o1000
const administrator = 0

const ownedBy = (found: Stats, laptop: Laptop): boolean =>
  found.uid === administrator || found.uid === laptop.programsOwner

/** A sticky folder above the helper's own is safe: in it nobody replaces what another user owns. */
const kept = (found: Stats, laptop: Laptop, above: boolean): boolean =>
  ownedBy(found, laptop) &&
  ((found.mode & othersWrite) === 0 || (above && (found.mode & sticky) !== 0))

/** Whether only the administrator can change the helper at a real path. Windows has no such owner to read. */
export async function onlyAdministratorChanges(path: string, laptop: Laptop): Promise<boolean> {
  if (laptop.platform === 'win32') return true
  if (!kept(await stat(path), laptop, false)) return false
  let folder = dirname(path)
  if (!kept(await stat(folder), laptop, false)) return false
  while (dirname(folder) !== folder) {
    folder = dirname(folder)
    if (!kept(await stat(folder), laptop, true)) return false
  }
  return true
}
