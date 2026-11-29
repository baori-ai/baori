import {
  chmodSync,
  cpSync,
  existsSync,
  lstatSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { basename, join, relative } from 'node:path'

import { checkConnections, checkStore } from '@baori/contract'

import { imageHoldsFields, imageHoldsLink } from '../../../errors/deploy/deploy-errors.js'
import { scanContext } from './secret-scan.js'

/** The compiled files the agent image carries, from the project root. Nothing else enters its build context. */
const carried = [
  '.baori/plans',
  '.baori/entries.json',
  '.baori/tools.json',
  '.baori/store.json',
  '.baori/connections.json',
] as const

/** The compiled files that must hold names and endpoints only, each with the contract check of its closed schema. */
const closed = [
  { file: '.baori/store.json', check: checkStore },
  { file: '.baori/connections.json', check: checkConnections },
] as const

/** True for a file that holds environment values: .env, .env.local and every other .env file. */
const isEnvFile = (path: string): boolean => basename(path).startsWith('.env')

/**
 * Refuses an image whose store.json or connections.json holds anything outside the names-and-endpoints schema of its
 * contract file, or is not JSON. The refusal names the file and where, never the value.
 */
function checkNamesAndEndpoints(root: string): void {
  for (const { file, check } of closed) {
    const path = join(root, file)
    if (!existsSync(path)) continue
    let value: unknown
    try {
      value = JSON.parse(readFileSync(path, 'utf8'))
    } catch {
      throw imageHoldsFields(file, ['the file is not JSON'])
    }
    const checked = check(value)
    if (!checked.ok) {
      throw imageHoldsFields(
        file,
        checked.problems.map(
          (problem) => `${problem.path === '' ? 'top level' : problem.path} ${problem.message}`,
        ),
      )
    }
  }
}

/**
 * Refuses a carried file, or anything inside a carried folder, that is a symbolic link, naming it from the project
 * root. A link is refused, never followed, so it cannot carry a .env file or a credentials file into the image.
 */
function refuseLinks(root: string, path: string): void {
  const held = lstatSync(path)
  if (held.isSymbolicLink()) throw imageHoldsLink(relative(root, path))
  if (!held.isDirectory()) return
  for (const name of readdirSync(path)) refuseLinks(root, join(path, name))
}

/**
 * Sets explicit modes on the staged copy: 0755 for folders and 0644 for files. The copy keeps the process umask, and
 * the guard in the image runs as another user, so under umask 077 it could not read store.json or connections.json.
 */
function openModes(path: string): void {
  if (lstatSync(path).isDirectory()) {
    chmodSync(path, 0o755)
    for (const name of readdirSync(path)) openModes(join(path, name))
    return
  }
  chmodSync(path, 0o644)
}

/** A clean build context: a folder with only the compiled files the image carries, and how to drop it. */
export interface ImageContext {
  readonly dir: string
  readonly drop: () => void
}

/**
 * Stages the build context: the carried files only, so no .env file of the project reaches the image. A symbolic link
 * under .baori is refused before anything is copied, and the copy follows none. The folder is dropped after the build.
 */
export function stageContext(root: string): ImageContext {
  for (const file of carried) {
    if (lstatSync(join(root, file), { throwIfNoEntry: false })) refuseLinks(root, join(root, file))
  }
  checkNamesAndEndpoints(root)
  const dir = mkdtempSync(join(tmpdir(), 'baori-image-'))
  chmodSync(dir, 0o755)
  const drop = (): void => {
    rmSync(dir, { recursive: true, force: true })
  }
  try {
    for (const file of carried) {
      if (!existsSync(join(root, file))) continue
      cpSync(join(root, file), join(dir, file), {
        recursive: true,
        dereference: false,
        filter: (from) => !isEnvFile(from),
      })
      openModes(join(dir, file))
    }
    scanContext(dir)
  } catch (error) {
    drop()
    throw error
  }
  return { dir, drop }
}
