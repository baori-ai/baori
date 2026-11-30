import { readFile } from 'node:fs/promises'
import { join, resolve } from 'node:path'

/** Where the repository's git folder is: `.git`, or the folder a worktree's `.git` file points at. */
async function gitDir(root: string): Promise<string> {
  const dot = join(root, '.git')
  try {
    const pointer = /^gitdir:\s*(.+)$/mu.exec(await readFile(dot, 'utf8'))
    return pointer?.[1] === undefined ? dot : resolve(root, pointer[1].trim())
  } catch {
    return dot
  }
}

/** The branch checked out in the project, read from HEAD without running git; null on a detached HEAD or none. */
export async function currentBranch(root: string): Promise<string | null> {
  try {
    const head = await readFile(join(await gitDir(root), 'HEAD'), 'utf8')
    return /^ref:\s*refs\/heads\/(.+)$/mu.exec(head)?.[1]?.trim() ?? null
  } catch {
    return null
  }
}
