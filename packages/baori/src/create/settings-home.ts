import { existsSync, realpathSync } from 'node:fs'
import { basename, dirname, join, resolve } from 'node:path'

import { APP_FOLDER } from './app-files.js'
import { gitSays, gitTopOf } from './checker-files.js'
import { insideProject } from './errors.js'

/**
 * Whether create runs in an existing repository: the git top with at least one commit, or a folder below the top. There
 * the host settings go inside the app folder, so the rest of the team's code keeps its own (issue 195). An empty
 * folder, one outside git and a fresh git init are a new project, with the settings at its top.
 */
export function inExistingRepository(target: string): boolean {
  const top = gitTopOf(target)
  if (top === undefined) return false
  return top !== target || gitSays(top, ['rev-parse', '--verify', '--quiet', 'HEAD']) !== undefined
}

/** Every folder above a path, nearest first, up to and with the last one. */
function foldersAbove(path: string, last: string | undefined): string[] {
  const above: string[] = []
  for (let folder = path; folder !== last && dirname(folder) !== folder;) {
    folder = dirname(folder)
    above.push(folder)
  }
  return above
}

/** The path with the links of its existing part followed, so a link into a project is no way round the check. */
function real(path: string): string {
  if (existsSync(path)) return realpathSync(path)
  return dirname(path) === path ? path : join(real(dirname(path)), basename(path))
}

/**
 * Refuses a folder that lies inside a Baori project, such as agents/app: a folder above it, up to the git top, holds
 * baori.config.ts. A second app beside the first, in its own parent folder, stays allowed.
 */
export function refuseInsideProject(folder: string): void {
  const target = resolve(folder)
  for (const path of new Set([target, real(target)])) {
    const app = foldersAbove(path, gitTopOf(path)).find((one) =>
      existsSync(join(one, 'baori.config.ts')),
    )
    if (app === undefined) continue
    throw insideProject(target, basename(app) === APP_FOLDER ? dirname(app) : app, app)
  }
}
