import { existsSync, mkdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { basename, dirname, join, relative } from 'node:path'

import type { DraftDescription } from '@baori/contract'

import type { CreateSeams } from '../seams/ai-first.js'
import { APP_FOLDER, type CreatedFile, appFiles } from './app-files.js'
import { agentsExists, conflicts, projectExists } from './errors.js'
import { moveInto, type Rename } from './move.js'
import { bundleFile } from './bundle-file.js'
import { type HookResult, gitTopOf, installPreCommit, paqadFiles } from './checker-files.js'
import { inExistingRepository } from './settings-home.js'

/** What baori create wrote: the app folder, every file relative to the folder it ran in, and the step count. */
export interface Created {
  readonly app: string
  /** The folder holding .paqad/: the git top level when there is one, else the folder create ran in. */
  readonly root: string
  readonly written: readonly string[]
  readonly steps: number
  /** True when create only added the missing bundle file to a project an earlier baori create made. */
  readonly bundleOnly?: true
  /** True when the project already had the bundle file, so create changed nothing. */
  readonly unchanged?: true
  /** True when the host settings are in the app folder, so that is the folder to open; else they are in root. */
  readonly settingsInApp?: true
  /** What happened to the pre-commit hook that keeps saved cases out of git. */
  readonly hook?: HookResult
}

/** Refuses a folder that already holds a Baori project or an agents/ folder. */
function refuseExisting(target: string): void {
  if (existsSync(join(target, 'baori.config.ts'))) throw projectExists(target)
  if (!existsSync(join(target, APP_FOLDER))) return
  if (existsSync(join(target, APP_FOLDER, 'baori.config.ts'))) throw projectExists(target)
  throw agentsExists(target)
}

/** Whether a folder holds a Baori project, at its root or under agents/. */
export const isBaoriProject = (target: string): boolean =>
  existsSync(join(target, 'baori.config.ts')) ||
  existsSync(join(target, APP_FOLDER, 'baori.config.ts'))

/** Where create put the bundle file of an earlier project: the git top, else the folder that holds agents/. */
function bundleHome(target: string, atRoot: boolean): string {
  const outside = atRoot && basename(target) === APP_FOLDER ? dirname(target) : target
  return gitTopOf(target) ?? outside
}

/**
 * Adds only a missing bundle file to a project an earlier baori create made, where create put it; says so when it
 * already has one; undefined when the folder is not a Baori project.
 */
export function addBundleToEarlierProject(target: string): Created | undefined {
  if (!isBaoriProject(target)) return undefined
  const atRoot = existsSync(join(target, 'baori.config.ts'))
  const bundle = bundleFile()
  const app = atRoot ? target : join(target, APP_FOLDER)
  const root = bundleHome(target, atRoot)
  if ([root, target].some((folder) => existsSync(join(folder, bundle.path))))
    return { app, root, written: [], steps: 0, bundleOnly: true, unchanged: true }
  writeAll(root, [bundle])
  const written = [relative(target, join(root, bundle.path))]
  return { app, root, written, steps: 0, bundleOnly: true }
}

function writeAll(root: string, files: readonly CreatedFile[]): void {
  for (const file of files) {
    mkdirSync(dirname(join(root, file.path)), { recursive: true })
    writeFileSync(join(root, file.path), file.text, { flag: 'wx' })
  }
}

/** Paqad's files: all of them for a repository with no .paqad/, else only a missing bundle file, nothing else. */
function checkerFiles(root: string, draft: DraftDescription): readonly CreatedFile[] {
  if (!existsSync(join(root, '.paqad'))) return paqadFiles(draft)
  const bundle = bundleFile()
  return existsSync(join(root, bundle.path)) ? [] : [bundle]
}

/** Whether a file is already in place with the very bytes create would write (A-03). */
const alreadyThere = (file: string, text: string): boolean =>
  statSync(file, { throwIfNoEntry: false })?.isFile() === true &&
  readFileSync(file, 'utf8') === text

/** One written file: where it goes, where it waits, and its path from the folder create ran in. */
interface Placed {
  readonly goesTo: string
  readonly waits: string
  readonly shown: string
}

/** Drops what is already in place with the same bytes, stops on what is there with other bytes, and gives the paths that will be written (A-03). */
function settle(placed: readonly Placed[], target: string): string[] {
  const clashing: string[] = []
  const kept: string[] = []
  for (const file of placed) {
    const path = relative(file.goesTo, join(target, file.shown))
    const inPlace = join(file.goesTo, path)
    if (!existsSync(inPlace)) kept.push(file.shown)
    else if (alreadyThere(inPlace, readFileSync(join(file.waits, path), 'utf8')))
      rmSync(join(file.waits, path))
    else clashing.push(file.shown)
  }
  if (clashing.length > 0) throw conflicts(clashing.sort())
  return kept
}

/** Where every written file goes and waits: the app under the target, Paqad's files under the root, the settings in theirs. */
function placedFiles(all: {
  appList: readonly CreatedFile[]
  rootList: readonly CreatedFile[]
  /** The settings files, and whether they go inside the app folder. */
  written: readonly string[]
  inApp: boolean
  target: string
  root: string
  out: string
  rootOut: string
}): Placed[] {
  const { target, root } = all
  const paqad = all.rootList.map((file) => file.path)
  const appPaths = [
    ...all.appList.map((file) => file.path),
    ...(all.inApp ? all.written.map((path) => `${APP_FOLDER}/${path}`) : []),
  ]
  const rootPaths = all.inApp ? paqad : [...paqad, ...all.written]
  return [
    ...appPaths.map((path) => ({ goesTo: target, waits: all.out, shown: path })),
    ...rootPaths.map((path) => ({
      goesTo: root,
      waits: all.rootOut,
      shown: relative(target, join(root, path)),
    })),
  ]
}

/**
 * Writes a new project from a checked draft description (I5, AF-D165): the app under agents/, Paqad's files at the
 * git top level (the folder itself outside git), the host sandbox settings beside them or, in an existing repository,
 * inside agents/ (issue 195), and the pre-commit hook that keeps saved cases out of git. Everything is written in a temp folder first and moved into place, so an
 * interrupted create leaves no half-written agents/ and never overwrites. A file already there with the same
 * bytes is skipped, so a rerun after a stop finishes; one with other bytes stops it. In a project an earlier
 * baori create made, it adds only a missing .paqad/configs/bundle.yaml and nothing else.
 */
export async function createProject(
  target: string,
  draft: DraftDescription,
  seams: CreateSeams & { readonly rename?: Rename },
): Promise<Created> {
  const added = addBundleToEarlierProject(target)
  if (added !== undefined && added.unchanged !== true) return added
  refuseExisting(target)
  const root = gitTopOf(target) ?? target
  const inApp = inExistingRepository(target)
  const temp = await seams.tempDir()
  const out = join(temp, 'project')
  const rootOut = root === target ? out : join(temp, 'root')
  try {
    const appList = appFiles(draft)
    const rootList = checkerFiles(root, draft)
    writeAll(out, appList)
    mkdirSync(rootOut, { recursive: true })
    writeAll(rootOut, rootList)
    const settingsOut = inApp ? join(out, APP_FOLDER) : rootOut
    const { written } = await seams.sandbox.write(settingsOut, ['claude-code', 'codex'])
    const placed = placedFiles({ appList, rootList, written, inApp, target, root, out, rootOut })
    const kept = settle(placed, target)
    mkdirSync(root, { recursive: true })
    if (rootOut !== out) moveInto(rootOut, root, seams.rename)
    mkdirSync(target, { recursive: true })
    moveInto(out, target, seams.rename)
    return {
      app: join(target, APP_FOLDER),
      root,
      written: kept.sort(),
      steps: draft.steps.length,
      hook: installPreCommit(target),
      ...(inApp ? { settingsInApp: true as const } : {}),
    }
  } finally {
    rmSync(temp, { recursive: true, force: true })
  }
}
