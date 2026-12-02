import { existsSync, mkdirSync, rmSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'

import type { DraftDescription } from '@baori/contract'

import type { CreateSeams } from '../seams/ai-first.js'
import { APP_FOLDER, type CreatedFile, appFiles } from './app-files.js'
import { agentsExists, conflicts, projectExists } from './errors.js'
import { moveInto, type Rename } from './move.js'
import { bundleFile } from './bundle-file.js'
import { paqadFiles } from './checker-files.js'

/** What baori create wrote: the app folder, every file relative to the folder it ran in, and the step count. */
export interface Created {
  readonly app: string
  readonly written: readonly string[]
  readonly steps: number
  /** True when create only added the missing bundle file to a project an earlier baori create made. */
  readonly bundleOnly?: true
  /** True when the project already had the bundle file, so create changed nothing. */
  readonly unchanged?: true
}

/** Refuses a folder that already holds a Baori project or an agents/ folder. */
function refuseExisting(target: string): void {
  if (existsSync(join(target, 'baori.config.ts'))) throw projectExists(target)
  if (!existsSync(join(target, APP_FOLDER))) return
  if (existsSync(join(target, APP_FOLDER, 'baori.config.ts'))) throw projectExists(target)
  throw agentsExists(target)
}

/** Adds only a missing bundle file to a project an earlier baori create made; says so when it already has one; undefined when the folder is not a Baori project. */
export function addBundleToEarlierProject(target: string): Created | undefined {
  const atRoot = existsSync(join(target, 'baori.config.ts'))
  if (!atRoot && !existsSync(join(target, APP_FOLDER, 'baori.config.ts'))) return undefined
  const bundle = bundleFile()
  const app = atRoot ? target : join(target, APP_FOLDER)
  if (existsSync(join(target, bundle.path)))
    return { app, written: [], steps: 0, bundleOnly: true, unchanged: true }
  writeAll(target, [bundle])
  return { app, written: [bundle.path], steps: 0, bundleOnly: true }
}

function writeAll(root: string, files: readonly CreatedFile[]): void {
  for (const file of files) {
    mkdirSync(dirname(join(root, file.path)), { recursive: true })
    writeFileSync(join(root, file.path), file.text, { flag: 'wx' })
  }
}

/** Paqad's files: all of them for a repository with no .paqad/, else only a missing bundle file, nothing else. */
function checkerFiles(target: string, draft: DraftDescription): readonly CreatedFile[] {
  if (!existsSync(join(target, '.paqad'))) return paqadFiles(draft)
  const bundle = bundleFile()
  return existsSync(join(target, bundle.path)) ? [] : [bundle]
}

/**
 * Writes a new project from a checked draft description (I5, AF-D165): the app under agents/, Paqad's files
 * at the root when there are none, and the host sandbox settings. Everything is written in a temp folder
 * first and moved into place, so an interrupted create leaves no half-written agents/ and never overwrites.
 * In a project an earlier baori create made, it adds only a missing .paqad/configs/bundle.yaml and nothing else.
 */
export async function createProject(
  target: string,
  draft: DraftDescription,
  seams: CreateSeams & { readonly rename?: Rename },
): Promise<Created> {
  const added = addBundleToEarlierProject(target)
  if (added !== undefined && added.unchanged !== true) return added
  refuseExisting(target)
  const temp = await seams.tempDir()
  const out = join(temp, 'project')
  try {
    const files = [...appFiles(draft), ...checkerFiles(target, draft)]
    writeAll(out, files)
    const { written } = await seams.sandbox.write(out, ['claude-code', 'codex'])
    const all = [...files.map((file) => file.path), ...written].sort()
    const clashing = all.filter((path) => existsSync(join(target, path)))
    if (clashing.length > 0) throw conflicts(clashing)
    mkdirSync(target, { recursive: true })
    moveInto(out, target, seams.rename)
    return { app: join(target, APP_FOLDER), written: all, steps: draft.steps.length }
  } finally {
    rmSync(temp, { recursive: true, force: true })
  }
}
