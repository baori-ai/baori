/**
 * Erasing one case from a project's files: the real case, its made-up copy and case test, every test, eval, fixture
 * and local receipt that names it and no other case, the saved report of the last baori test, and its freeze entry. The search streams every file for the id,
 * never prints what a file holds, and lists any other file that still names the case so nothing is left behind
 * unseen: a shared test naming other cases too, build output (dist, build, coverage, .paqad) and the signed
 * release bundles under .baori/ship, which are listed apart because their bytes are signed.
 */
import { createReadStream } from 'node:fs'
import { readdir, rm, rmdir, writeFile } from 'node:fs/promises'
import { dirname, join, sep } from 'node:path'

import { savedReportPath } from '../../case-test/saved-report.js'
import { casePathsOf, frozenPath, readFrozen } from '../../seams/case.js'
import { caseNotFound } from '../../seams/errors.js'

/** What an erase did, by path relative to the project folder. */
export interface EraseReport {
  readonly removed: readonly string[]
  readonly froze: boolean
  readonly stillNaming: readonly string[]
  readonly inBundles: readonly string[]
}

/** The committed record of erased cases (ids and fingerprints only), relative to the project folder. */
export const erasedPath = '.baori/erased.json'

const skippedFolders = new Set(['.git', 'node_modules'])
/** Folders whose files are reported but never removed: build output a build writes again. */
const reportOnly = new Set(['dist', 'build', 'coverage', '.paqad'])
const anyCaseId = /C-[0-7][0-9A-HJKMNP-TV-Z]{25}/giu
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

/** True when a file of a project is one the erase removes whole: it is a test, eval, fixture, case or receipt. */
const isErasable = (path: string): boolean => {
  const parts = path.split(sep)
  const folders = parts.slice(0, -1)
  const inBaori = parts[0] === '.baori'
  if (inBaori) return folders.some((part) => part === 'cases' || part === 'receipts')
  return folders.some((part) => ownFolders.has(part)) || testName.test(parts.at(-1) ?? '')
}

/** Where a file sits: in the project, in build output that is only reported, or in a signed release bundle. */
type Place = 'project' | 'report' | 'bundle'

async function* filesUnder(
  root: string,
  folder: string,
  place: Place = 'project',
): AsyncGenerator<{ path: string; place: Place }> {
  for (const entry of await readdir(join(root, folder), { withFileTypes: true })) {
    const path = join(folder, entry.name)
    if (entry.isDirectory()) {
      if (skippedFolders.has(entry.name)) continue
      const inner = path === bundles ? 'bundle' : reportOnly.has(entry.name) ? 'report' : place
      yield* filesUnder(root, path, place === 'project' ? inner : place)
    } else if (entry.isFile()) yield { path, place }
  }
}

/** The case ids a file names, in lowercase, read as a stream so a file of any size is searched whole. */
async function idsIn(root: string, path: string): Promise<Set<string>> {
  const found = new Set<string>()
  let tail = ''
  for await (const chunk of createReadStream(join(root, path))) {
    const text = tail + (chunk as Buffer).toString('latin1')
    for (const hit of text.matchAll(anyCaseId)) found.add(hit[0].toLowerCase())
    tail = text.slice(-27)
  }
  for (const hit of path.matchAll(anyCaseId)) found.add(hit[0].toLowerCase())
  return found
}

/** What erase does with one file: nothing when it does not name the case, else erase, keep and list, or list as signed. */
async function fateOf(
  root: string,
  { path, place }: { path: string; place: Place },
  id: string,
): Promise<'none' | 'erased' | 'kept' | 'bundle'> {
  if (path === frozenPath.replaceAll('/', sep) || path === erasedPath.replaceAll('/', sep))
    return 'none'
  const ids = await idsIn(root, path)
  if (!ids.has(id.toLowerCase())) return 'none'
  if (place === 'bundle') return 'bundle'
  if (path === savedReportPath) return 'erased'
  const alone = path.includes(id) || ids.size === 1
  return place === 'project' && isErasable(path) && alone ? 'erased' : 'kept'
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
 * Removes every file of the project that is a case, test, eval, fixture or receipt naming the case (and, unless its
 * name holds the id, no other case), and its freeze entry. Refuses case-not-found when nothing names it.
 */
export async function eraseCase(root: string, id: string): Promise<EraseReport> {
  casePathsOf(id)
  const removed: string[] = []
  const stillNaming: string[] = []
  const inBundles: string[] = []
  for await (const file of filesUnder(root, '.')) {
    const { path } = file
    const fate = await fateOf(root, file, id)
    if (fate === 'bundle') inBundles.push(path)
    else if (fate === 'kept') stillNaming.push(path)
    else if (fate === 'erased') {
      await rm(join(root, path), { force: true })
      removed.push(path)
      await dropEmptyFolders(root, dirname(path))
    }
  }
  const froze = await dropFreezeEntry(root, id)
  const named = removed.length + stillNaming.length + inBundles.length
  if (named === 0 && !froze) throw caseNotFound(id)
  return {
    removed: removed.sort(),
    froze,
    stillNaming: stillNaming.sort(),
    inBundles: inBundles.sort(),
  }
}
