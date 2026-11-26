/**
 * Erasing one case from a project's files: the real case, its made-up copy and case test, every test, eval, fixture
 * and local receipt that names it, and its freeze entry. The search reads whole files for the id, never prints
 * what a file holds, and lists any other file that still names the case so nothing is left behind unseen.
 */
import { lstat, readdir, readFile, rm, rmdir, writeFile } from 'node:fs/promises'
import { dirname, join, sep } from 'node:path'

import { casePathsOf, frozenPath, readFrozen } from '../../seams/case.js'
import { caseNotFound } from '../../seams/errors.js'

/** What an erase did, by path relative to the project folder. */
export interface EraseReport {
  readonly removed: readonly string[]
  readonly froze: boolean
  readonly stillNaming: readonly string[]
}

const skippedFolders = new Set(['.git', 'node_modules', 'dist', 'build', 'coverage', '.paqad'])
const ownFolders = new Set([
  'tests',
  'test',
  'evals',
  'eval',
  'fixtures',
  '__fixtures__',
  'receipts',
  'cases',
])
/** The signed release bundles: their bytes are signed, so they keep the case id and fingerprint (never the content). */
const bundles = join('.baori', 'ship')
const testName = /\.(?:test|spec|eval)\./u
const biggestFile = 16 * 1024 * 1024

/** True when a file of a project is one the erase removes whole: it is a test, eval, fixture, case or receipt. */
const isErasable = (path: string): boolean => {
  const parts = path.split(sep)
  const folders = parts.slice(0, -1)
  const inBaori = parts[0] === '.baori'
  if (inBaori) return folders.some((part) => part === 'cases' || part === 'receipts')
  return folders.some((part) => ownFolders.has(part)) || testName.test(parts.at(-1) ?? '')
}

async function* filesUnder(root: string, folder: string): AsyncGenerator<string> {
  for (const entry of await readdir(join(root, folder), { withFileTypes: true })) {
    const path = join(folder, entry.name)
    if (entry.isDirectory()) {
      if (!skippedFolders.has(entry.name) && path !== bundles) yield* filesUnder(root, path)
    } else if (entry.isFile()) yield path
  }
}

async function names(root: string, path: string, id: string): Promise<boolean> {
  if (path.includes(id)) return true
  const { size } = await lstat(join(root, path))
  if (size > biggestFile) return false
  const bytes = await readFile(join(root, path))
  return bytes.includes(id) || bytes.toString('latin1').toLowerCase().includes(id.toLowerCase())
}

/** Removes the folders a removed file leaves empty, up to the project folder. */
async function dropEmptyFolders(root: string, folder: string): Promise<void> {
  for (let here = folder; here !== '.'; here = dirname(here)) {
    if ((await readdir(join(root, here))).length > 0) return
    await rmdir(join(root, here))
  }
}

async function dropFreezeEntry(root: string, id: string): Promise<boolean> {
  const record = await readFrozen(root)
  if (!(id in record.cases)) return false
  const rest = Object.fromEntries(Object.entries(record.cases).filter(([key]) => key !== id))
  await writeFile(join(root, frozenPath), `${JSON.stringify({ cases: rest }, null, 2)}\n`)
  return true
}

/**
 * Removes every file of the project that is a case, test, eval, fixture or receipt naming the case, and its
 * freeze entry. Refuses case-not-found when nothing names it.
 */
export async function eraseCase(root: string, id: string): Promise<EraseReport> {
  casePathsOf(id)
  const removed: string[] = []
  const stillNaming: string[] = []
  for await (const path of filesUnder(root, '.')) {
    if (path === frozenPath.replaceAll('/', sep) || !(await names(root, path, id))) continue
    if (isErasable(path)) {
      await rm(join(root, path), { force: true })
      removed.push(path)
      await dropEmptyFolders(root, dirname(path))
    } else stillNaming.push(path)
  }
  const froze = await dropFreezeEntry(root, id)
  if (removed.length === 0 && stillNaming.length === 0 && !froze) throw caseNotFound(id)
  return { removed: removed.sort(), froze, stillNaming: stillNaming.sort() }
}
