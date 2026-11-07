import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

import { checkKeys, explain, type Key } from '@baori/contract'

import { keyFileBroken } from '../../errors/keys.js'
import { keysFile, realFolder } from '../build/plans-folder.js'
import { writeWhole } from '../build/write-whole.js'

/** The keys of a project, as .baori/keys.json holds them: names, hashes, permissions and expiry. */
export function readKeys(root: string): Key[] {
  const file = join(root, keysFile)
  if (!existsSync(file)) return []
  let parsed: unknown
  try {
    parsed = JSON.parse(readFileSync(file, 'utf8'))
  } catch {
    throw keyFileBroken('it is not JSON')
  }
  const checked = checkKeys(parsed)
  if (!checked.ok) throw keyFileBroken(explain(checked.problems).replace(/\n/g, '; '))
  return checked.value.keys
}

/** Writes the keys whole, readable by this user only, never through a link. */
export function writeKeys(root: string, keys: readonly Key[]): void {
  realFolder(root, '.baori')
  writeWhole(join(root, keysFile), `${JSON.stringify({ keys }, null, 2)}\n`, 0o600)
}
