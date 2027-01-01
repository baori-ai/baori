import { existsSync, readdirSync } from 'node:fs'
import { cp, mkdir, rename, rm } from 'node:fs/promises'
import { join } from 'node:path'

import { exampleNotShipped, exampleUnknown, folderNotEmpty } from '../errors.js'
import { packageRoot } from './root.js'

const examplesFolder = join(packageRoot, 'examples')

/** Every example a release ships, as scripts/ship-examples.mjs copies them: named where a build holds no files. */
const released = [
  'acme-shop',
  'ask-the-handbook',
  'lead-follow-up',
  'meeting-follow-up',
  'support-triage',
]

/** The examples: the folders under <package root>/examples, sorted, or the released names where a build has none. */
export function shippedExamples(folder: string = examplesFolder): readonly string[] {
  if (!existsSync(folder)) return released
  return readdirSync(folder, { withFileTypes: true })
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
export async function copyExample(
  name: string,
  target: string,
  folder: string = examplesFolder,
): Promise<{ app: string }> {
  const names = shippedExamples(folder)
  if (!names.includes(name)) throw exampleUnknown(name, names)
  const from = join(folder, name)
  if (!existsSync(from)) throw exampleNotShipped(name)
  const existed = existsSync(target)
  if (existed && !isEmpty(target)) throw folderNotEmpty(target)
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
