import { cpSync, existsSync, readdirSync, renameSync, rmSync } from 'node:fs'
import { basename, dirname, join } from 'node:path'

/** Renames a file or folder. A test gives its own to stop a move half way. */
export type Rename = (from: string, to: string) => void

/** Moves one entry; across disks it copies to a hidden sibling first, so the last step is always one rename. */
function moveOne(from: string, to: string, rename: Rename): void {
  try {
    rename(from, to)
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code !== 'EXDEV') throw error
    const staging = join(dirname(to), `.baori-create-${String(process.pid)}-${basename(to)}`)
    try {
      cpSync(from, staging, { recursive: true, errorOnExist: true, force: false })
      rename(staging, to)
    } finally {
      rmSync(staging, { recursive: true, force: true })
    }
  }
}

/** The app folder moves last, so a stop before it leaves no agents/ at all. */
const lastAgents = (names: readonly string[]): string[] =>
  [...names].sort((a, b) => Number(a === 'agents') - Number(b === 'agents') || a.localeCompare(b))

/** How entries move, and what has moved so far, to take back on a failure. */
interface Moving {
  readonly rename: Rename
  readonly moved: string[]
}

function moveEach(from: string, to: string, moving: Moving): void {
  for (const name of lastAgents(readdirSync(from))) {
    const target = join(to, name)
    if (existsSync(target)) {
      moveEach(join(from, name), target, moving)
      continue
    }
    moveOne(join(from, name), target, moving.rename)
    moving.moved.push(target)
  }
}

/**
 * Moves everything written in the temp folder into place, merging into folders that already exist and
 * never replacing a file. When a move fails, what was already moved is removed again, so the folder is
 * as it was before create ran.
 */
export function moveInto(from: string, to: string, rename: Rename = renameSync): void {
  const moved: string[] = []
  try {
    moveEach(from, to, { rename, moved })
  } catch (error) {
    for (const path of moved.reverse()) rmSync(path, { recursive: true, force: true })
    throw error
  }
}
