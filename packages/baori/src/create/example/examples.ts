import { existsSync, readdirSync } from 'node:fs'
import { cp, mkdir, rename, rm } from 'node:fs/promises'
import { join } from 'node:path'

import { exampleUnknown, folderNotEmpty } from '../errors.js'
import { packageRoot } from './root.js'

const examplesFolder = join(packageRoot, 'examples')

/** The examples in the packed package, sorted: exactly the folders under <package root>/examples. */
export function shippedExamples(): readonly string[] {
  if (!existsSync(examplesFolder)) return []
  return readdirSync(examplesFolder, { withFileTypes: true })
    .filter((entry) => entry.isDirectory())
    .map((entry) => entry.name)
    .sort()
}

const isEmpty = (folder: string): boolean => readdirSync(folder).length === 0

/** Removes what a failed copy left, never anything that was in the folder before. */
async function undo(target: string, existed: boolean, added: readonly string[]): Promise<void> {
  const gone = { recursive: true, force: true }
  if (!existed) await rm(target, gone)
  else for (const name of added) await rm(join(target, name), gone)
}

/**
 * Copies one shipped example into an empty or new folder, with no network call. The app lands under agents/
 * (AF-D165). A folder with anything in it is refused untouched, and a failed copy leaves nothing behind.
 */
export async function copyExample(name: string, target: string): Promise<{ app: string }> {
  if (!shippedExamples().includes(name)) throw exampleUnknown(name, shippedExamples())
  const existed = existsSync(target)
  if (existed && !isEmpty(target)) throw folderNotEmpty(target)
  const from = join(examplesFolder, name)
  await mkdir(target, { recursive: true })
  const added = readdirSync(from)
  try {
    await cp(from, target, { recursive: true })
    const ignore = join(target, 'gitignore')
    if (existsSync(ignore)) await rename(ignore, join(target, '.gitignore'))
  } catch (error) {
    await undo(target, existed, added)
    throw error
  }
  return { app: join(target, 'agents') }
}
