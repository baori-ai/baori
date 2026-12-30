/**
 * Where the presence helper is: BAORI_PRESENCE_HELPER when it is an absolute path outside the project, else the fixed
 * install location of the operating system. Never a PATH lookup and never the project folder, so nothing a project
 * ships can stand in for the helper.
 */
import { constants } from 'node:fs'
import { access, open, realpath, stat } from 'node:fs/promises'
import { isAbsolute, win32 } from 'node:path'

import { signerHelperMissing, signerHelperUnsafe, signerHelperVariable } from './errors.ts'
import { onlyAdministratorChanges } from './helper-owner.ts'
import type { ProjectRef } from './types.ts'
import { insideProject, type Laptop } from './places.ts'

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

const namedBy = (laptop: Laptop): string | undefined => {
  const named = laptop.env(helperVariable)
  return named === '' ? undefined : named
}

/**
 * The first bytes of a program: a script's #!, an ELF or Mach-O binary, or a Windows PE. Linux runs any other
 * executable file through /bin/sh, so a file that starts with none of them is refused before it is started.
 */
const programStarts: readonly (readonly number[])[] = [
  [0x23, 0x21],
  [0x7f, 0x45, 0x4c, 0x46],
  [0xfe, 0xed, 0xfa, 0xce],
  [0xfe, 0xed, 0xfa, 0xcf],
  [0xce, 0xfa, 0xed, 0xfe],
  [0xcf, 0xfa, 0xed, 0xfe],
  [0xca, 0xfe, 0xba, 0xbe],
  [0x4d, 0x5a],
]

async function startsAsProgram(path: string): Promise<boolean> {
  const file = await open(path, 'r')
  try {
    const head = Buffer.alloc(4)
    const { bytesRead } = await file.read(head, 0, 4, 0)
    return programStarts.some(
      (start) => bytesRead >= start.length && start.every((byte, at) => head[at] === byte),
    )
  } finally {
    await file.close()
  }
}

async function runnable(path: string, laptop: Laptop): Promise<boolean> {
  try {
    if (!(await stat(path)).isFile()) return false
    if (laptop.platform !== 'win32') await access(path, constants.X_OK)
    return await startsAsProgram(path)
  } catch {
    return false
  }
}

async function programAt(path: string | undefined, project: ProjectRef, laptop: Laptop) {
  if (path === undefined || !(await runnable(path, laptop))) throw signerHelperMissing()
  const real = await realpath(path)
  if (await insideProject(real, project.root)) throw signerHelperMissing()
  return real
}

/**
 * The real path of the helper at the fixed location, for enrolment too. BAORI_PRESENCE_HELPER is refused with
 * signer-helper-variable, and a helper someone else than the administrator can change with signer-helper-unsafe.
 */
export async function resolveInstalled(
  project: ProjectRef,
  laptop: Laptop,
  installed: string | undefined = installedHelperPath(laptop),
): Promise<string> {
  if (namedBy(laptop) !== undefined) throw signerHelperVariable()
  const real = await programAt(installed, project, laptop)
  if (!(await onlyAdministratorChanges(real, laptop))) throw signerHelperUnsafe()
  return real
}

/**
 * The real path of the presence helper to run, or signer-helper-missing: no helper there, a relative
 * BAORI_PRESENCE_HELPER, a helper inside the project folder, or a file that is not an executable program. The installed
 * one is also refused when someone else can change it. installed stands in for the fixed location in tests; it defaults
 * to installedHelperPath.
 */
export async function resolveHelper(
  project: ProjectRef,
  laptop: Laptop,
  installed: string | undefined = installedHelperPath(laptop),
): Promise<string> {
  const named = namedBy(laptop)
  if (named === undefined) return resolveInstalled(project, laptop, installed)
  return programAt(isAbsolute(named) ? named : undefined, project, laptop)
}
