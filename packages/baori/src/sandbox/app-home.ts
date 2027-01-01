/**
 * Where a Baori app is and which folder holds the host settings baori create wrote for it: the app folder in an
 * existing repository, the top in a new project and in every project made before issue 195. The session check and the
 * plugin's app guard read the same answer here.
 */
import { spawnSync } from 'node:child_process'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { basename, dirname, join, relative } from 'node:path'

import { HOST_FILES } from './host-settings.js'

/** The folder create writes an app in. */
const APP = 'agents'
const CONFIG = 'baori.config.ts'
const files = Object.values(HOST_FILES)

/** Words only Baori's own settings hold; a team's settings that merely turn the plugin on do not count. */
const marks = ['.baori/set-aside', 'Baori keeps Codex sandboxed']
const marked = (text: string): boolean => marks.some((mark) => text.includes(mark))

/** A folder and every folder above it, nearest first. */
function upFrom(folder: string): string[] {
  const all = [folder]
  for (let at = folder; dirname(at) !== at; at = dirname(at)) all.push(dirname(at))
  return all
}

const gitTop = (folder: string): string | undefined =>
  upFrom(folder).find((one) => existsSync(join(one, '.git')))

/** The app a path is in, or the path itself when it is one. */
export const appHolding = (path: string): string | undefined =>
  upFrom(path).find((one) => existsSync(join(one, CONFIG)))

/** The app nearest to a folder, looking up to the git top: the one it is in, or agents/ beside a folder above it. */
export function nearestApp(folder: string): string | undefined {
  const top = gitTop(folder)
  for (const one of upFrom(folder)) {
    const app = [one, join(one, APP)].find((at) => existsSync(join(at, CONFIG)))
    if (app !== undefined || one === top) return app
  }
  return undefined
}

/** Where .paqad/ of an app is, and the host settings of a new project: the git top, else the folder holding agents/. */
export const topOf = (app: string): string =>
  gitTop(app) ?? (basename(app) === APP ? dirname(app) : app)

const textOf = (file: string): string => {
  try {
    return readFileSync(file, 'utf8')
  } catch {
    return ''
  }
}

const git = (folder: string, args: readonly string[]): string | undefined => {
  const ran = spawnSync('git', ['-C', folder, ...args], { encoding: 'utf8', timeout: 5000 })
  return ran.status === 0 ? ran.stdout : undefined
}

/** True when git knows a file at a path, also one that is gone from the disk, or cannot say. */
export const inIndex = (folder: string, path: string): boolean =>
  git(folder, ['--literal-pathspecs', 'ls-files', '--', path]) !== ''

/** The last committed text of a settings file, for one that is gone or changed in the folder. */
const committed = (top: string, folder: string, file: string): string | undefined =>
  git(top, ['show', `HEAD:${relative(top, join(folder, file)).replaceAll('\\', '/')}`])

/** True when a folder holds a settings file of any host, whoever wrote it. */
export const holdsSettings = (folder: string): boolean =>
  files.some((file) => existsSync(join(folder, file)))

/**
 * The folder that holds Baori's settings of an app, read from the files themselves, or from the last commit when they
 * are gone or no longer Baori's. Undefined when nothing says where they were.
 */
export function settingsFolder(app: string): string | undefined {
  const top = topOf(app)
  const has = (folder: string): boolean => files.some((file) => marked(textOf(join(folder, file))))
  if (top === app || has(app)) return app
  if (has(top)) return top
  if (files.some((file) => marked(committed(top, top, file) ?? ''))) return top
  if (holdsSettings(app)) return app
  return files.some((file) => committed(top, app, file) !== undefined) ? app : undefined
}

/** How deep, and through how many folders, an app that git does not know yet is looked for. */
const DEPTH = 4
const FOLDERS = 2000

/** The apps in new folders below the top, in a walk with a fixed end: never the whole repository. */
function newApps(top: string): string[] {
  const found: string[] = []
  let level = [top]
  let seen = 0
  for (let depth = 0; depth < DEPTH && seen < FOLDERS; depth += 1) {
    const next: string[] = []
    for (const folder of level.slice(0, FOLDERS - seen)) next.push(...foldersIn(folder))
    seen += level.length
    found.push(...next.filter((one) => basename(one) === APP && existsSync(join(one, CONFIG))))
    level = next
  }
  return found
}

function foldersIn(folder: string): string[] {
  try {
    return readdirSync(folder, { withFileTypes: true })
      .filter(
        (one) => one.isDirectory() && one.name !== 'node_modules' && !one.name.startsWith('.'),
      )
      .map((one) => join(folder, one.name))
  } catch {
    return []
  }
}

/** Every app at or below the top of a folder's repository whose settings are inside the app itself. */
export function appsWithOwnSettings(folder: string): string[] {
  const top = gitTop(folder) ?? folder
  const pathspecs = [`:(top)${APP}/${CONFIG}`, `:(top,glob)**/${APP}/${CONFIG}`]
  const known = git(top, ['ls-files', '-z', '--', ...pathspecs]) ?? ''
  const tracked = known
    .split('\0')
    .filter((path) => path !== '')
    .map((path) => dirname(join(top, path)))
  const all = [...new Set([...tracked, ...newApps(top)])]
  return all.filter((app) => topOf(app) !== app && settingsFolder(app) === app)
}
