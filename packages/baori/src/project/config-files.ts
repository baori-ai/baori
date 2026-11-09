import { readdirSync, statSync } from 'node:fs'
import { join } from 'node:path'

import { bothForms } from '../errors/config/connections.js'

const LOADED = /^[^.].*(?<!\.test|\.spec|\.d)\.ts$/u

const isFolder = (path: string): boolean =>
  statSync(path, { throwIfNoEntry: false })?.isDirectory() === true

const codeIn = (folder: string): string[] =>
  readdirSync(folder)
    .filter((name) => LOADED.test(name))
    .sort()

/**
 * The files of config/ the build loads, root-relative and sorted: config/*.ts, then one file per
 * connection in config/connections/ when that folder is the form used. Both forms at once stop.
 */
export function configFilesOf(root: string): string[] {
  const config = join(root, 'config')
  if (!isFolder(config)) return []
  const top = codeIn(config).map((name) => `config/${name}`)
  const folder = join(config, 'connections')
  if (!isFolder(folder)) return top
  if (top.includes('config/connections.ts')) throw bothForms()
  return [...top, ...codeIn(folder).map((name) => `config/connections/${name}`)]
}
