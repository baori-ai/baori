import { existsSync, lstatSync, mkdirSync, realpathSync, writeFileSync } from 'node:fs'
import { dirname, isAbsolute, join, relative, sep } from 'node:path'

import { makeExists, makeNoProject, makeOutsideProject } from '../../../errors/make/make.js'

/** The files one make command writes, by their path in the project, and the command that is named in a refusal. */
export interface NewFiles {
  readonly command: string
  readonly files: Readonly<Record<string, string>>
}

const isThere = (path: string): boolean => lstatSync(path, { throwIfNoEntry: false }) !== undefined

/** The nearest folder above a path that is there. */
function nearest(path: string): string {
  let at = dirname(path)
  while (!isThere(at)) at = dirname(at)
  return at
}

/** Whether a new file would really land under the root, whatever links its folders are. */
export function staysInside(root: string, file: string): boolean {
  const folder = nearest(join(root, file))
  if (!existsSync(folder)) return false
  const away = relative(realpathSync(root), realpathSync(folder))
  return away !== '..' && !away.startsWith(`..${sep}`) && !isAbsolute(away)
}

/** Refuses a folder that is no Baori project. */
export function requireProject(root: string, command: string): void {
  if (!existsSync(join(root, 'baori.config.ts'))) throw makeNoProject(root, command)
}

/** Writes new files into a project. Every one is checked first, so a refusal has written nothing. */
export function writeNew(root: string, { command, files }: NewFiles): void {
  requireProject(root, command)
  for (const file of Object.keys(files)) {
    if (!staysInside(root, file)) throw makeOutsideProject(file)
    if (isThere(join(root, file))) throw makeExists(`The file ${file}`, command)
  }
  for (const [file, text] of Object.entries(files)) {
    mkdirSync(dirname(join(root, file)), { recursive: true })
    writeFileSync(join(root, file), text, { flag: 'wx' })
  }
}
