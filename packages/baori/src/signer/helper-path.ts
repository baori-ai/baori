/**
 * Where the presence helper is: BAORI_PRESENCE_HELPER when it is an absolute path outside the project, else the fixed
 * install location of the operating system. Never a PATH lookup and never the project folder, so nothing a project
 * ships can stand in for the helper.
 */
import { constants } from 'node:fs'
import { access, realpath, stat } from 'node:fs/promises'
import { isAbsolute, win32 } from 'node:path'

import { signerHelperMissing } from '../seams/errors.js'
import type { ProjectRef } from '../seams/signer.js'
import { insideProject, type Laptop } from './places.js'

/** The variable that names the presence helper; only an absolute path outside the project counts. */
export const helperVariable = 'BAORI_PRESENCE_HELPER'

const programFiles = (laptop: Laptop): string | undefined => {
  const named = laptop.env('ProgramFiles') ?? 'C:\\Program Files'
  return win32.isAbsolute(named)
    ? win32.join(named, 'Baori', 'baori-presence-helper.exe')
    : undefined
}

const fixedPaths: ReadonlyMap<NodeJS.Platform, string> = new Map([
  ['darwin', '/Library/Application Support/Baori/baori-presence-helper'],
  ['linux', '/usr/lib/baori/baori-presence-helper'],
] as const)

/** The fixed install location of the presence helper on an operating system, or undefined where there is none. */
export function installedHelperPath(laptop: Laptop): string | undefined {
  if (laptop.platform === 'win32') return programFiles(laptop)
  return fixedPaths.get(laptop.platform)
}

const namedPath = (laptop: Laptop, installed: string | undefined): string | undefined => {
  const named = laptop.env(helperVariable)
  if (named === undefined || named === '') return installed
  return isAbsolute(named) ? named : undefined
}

async function runnable(path: string, laptop: Laptop): Promise<boolean> {
  try {
    if (!(await stat(path)).isFile()) return false
    if (laptop.platform !== 'win32') await access(path, constants.X_OK)
    return true
  } catch {
    return false
  }
}

/**
 * The real path of the presence helper to run, or signer-helper-missing: no helper there, a relative
 * BAORI_PRESENCE_HELPER, a helper inside the project folder, or a file that is not an executable. installed stands in
 * for the fixed location in tests; it defaults to installedHelperPath.
 */
export async function resolveHelper(
  project: ProjectRef,
  laptop: Laptop,
  installed: string | undefined = installedHelperPath(laptop),
): Promise<string> {
  const path = namedPath(laptop, installed)
  if (path === undefined || !(await runnable(path, laptop))) throw signerHelperMissing()
  const real = await realpath(path)
  if (await insideProject(real, project.root)) throw signerHelperMissing()
  return real
}
