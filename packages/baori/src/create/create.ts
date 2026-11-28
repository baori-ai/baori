import { existsSync, mkdirSync, rmSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'

import type { DraftDescription } from '@baori/contract'

import type { CreateSeams } from '../seams/ai-first.js'
import { APP_FOLDER, type CreatedFile, appFiles } from './app-files.js'
import { agentsExists, conflicts, projectExists } from './errors.js'
import { moveInto, type Rename } from './move.js'
import { paqadFiles } from './checker-files.js'

/** What baori create wrote: the app folder, every file relative to the folder it ran in, and the step count. */
export interface Created {
  readonly app: string
  readonly written: readonly string[]
  readonly steps: number
}

/** Refuses a folder that already holds a Baori project or an agents/ folder. */
function refuseExisting(target: string): void {
  if (existsSync(join(target, 'baori.config.ts'))) throw projectExists(target)
  if (!existsSync(join(target, APP_FOLDER))) return
  if (existsSync(join(target, APP_FOLDER, 'baori.config.ts'))) throw projectExists(target)
  throw agentsExists(target)
}

function writeAll(root: string, files: readonly CreatedFile[]): void {
  for (const file of files) {
    mkdirSync(dirname(join(root, file.path)), { recursive: true })
    writeFileSync(join(root, file.path), file.text, { flag: 'wx' })
  }
}

/**
 * Writes a new project from a checked draft description (I5, AF-D165): the app under agents/, Paqad's files
 * at the root when there are none, and the host sandbox settings. Everything is written in a temp folder
 * first and moved into place, so an interrupted create leaves no half-written agents/ and never overwrites.
 */
export async function createProject(
  target: string,
  draft: DraftDescription,
  seams: CreateSeams & { readonly rename?: Rename },
): Promise<Created> {
  refuseExisting(target)
  const temp = await seams.tempDir()
  const out = join(temp, 'project')
  try {
    const files = [
      ...appFiles(draft),
      ...(existsSync(join(target, '.paqad')) ? [] : paqadFiles(draft)),
    ]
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
