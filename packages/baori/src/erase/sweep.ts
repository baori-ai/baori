/**
 * The erase sweep of other laptops (I32, AF-D149). An erase writes the digests of the erased case ids and the case
 * fingerprints to the committed record .baori/erased.json: hashes only, so no file names the case and none holds
 * what a case holds. At each plugin start a laptop
 * runs the sweep, which erases every local case the record names, so a person erased on one laptop is gone from the
 * next laptop that pulls the record.
 */
import { createHash } from 'node:crypto'
import { readdir, readFile, writeFile, mkdir } from 'node:fs/promises'
import { dirname, join } from 'node:path'

import { erasedPath, eraseCase } from '../cli/erase/erase-case.js'
import { caseFingerprint } from '../seams/case.js'

/** The erased cases: the digests of their ids and their fingerprints. */
export interface ErasedRecord {
  readonly case_id_digests: readonly string[]
  readonly case_fingerprints: readonly string[]
}

/** What an erase adds to the record: case ids (kept as digests) and case fingerprints. */
export interface ErasedCases {
  readonly case_ids?: readonly string[]
  readonly case_fingerprints?: readonly string[]
}

const caseId = /^C-[0-7][0-9A-HJKMNP-TV-Z]{25}$/u
const digest = /^sha256:[0-9a-f]{64}$/u

/** The digest of a case id as the record keeps it. */
export const caseIdDigest = (id: string): string =>
  `sha256:${createHash('sha256').update(id).digest('hex')}`

const empty: ErasedRecord = { case_id_digests: [], case_fingerprints: [] }

const listOf = (value: unknown, pattern: RegExp): string[] =>
  Array.isArray(value)
    ? value.filter((one): one is string => typeof one === 'string' && pattern.test(one))
    : []

/** The erased record of a project, empty when there is none or it cannot be read. */
export async function readErased(root: string): Promise<ErasedRecord> {
  let parsed: unknown
  try {
    parsed = JSON.parse(await readFile(join(root, erasedPath), 'utf8'))
  } catch {
    return empty
  }
  const held = (typeof parsed === 'object' && parsed !== null ? parsed : {}) as Record<
    string,
    unknown
  >
  return {
    case_id_digests: listOf(held.case_id_digests, digest),
    case_fingerprints: listOf(held.case_fingerprints, digest),
  }
}

/** Adds case ids and fingerprints to the erased record, each once, sorted so two laptops write the same bytes. */
export async function recordErased(root: string, added: ErasedCases): Promise<void> {
  const held = await readErased(root)
  const merged = (now: readonly string[], more: readonly string[] = []): string[] =>
    [...new Set([...now, ...more])].sort()
  const next: ErasedRecord = {
    case_id_digests: merged(held.case_id_digests, listOf(added.case_ids, caseId).map(caseIdDigest)),
    case_fingerprints: merged(held.case_fingerprints, listOf(added.case_fingerprints, digest)),
  }
  const file = join(root, erasedPath)
  await mkdir(dirname(file), { recursive: true })
  await writeFile(file, `${JSON.stringify(next, null, 2)}\n`)
}

/** The local cases of a project: each id with its fingerprint, none when the folder is not there. */
async function localCases(root: string): Promise<{ id: string; fingerprint: string }[]> {
  let names: string[]
  try {
    names = await readdir(join(root, '.baori/cases'))
  } catch {
    return []
  }
  const cases = []
  for (const name of names.filter((one) => one.endsWith('.yaml'))) {
    const id = name.slice(0, -'.yaml'.length)
    if (!caseId.test(id)) continue
    const text = await readFile(join(root, '.baori/cases', name), 'utf8')
    cases.push({ id, fingerprint: caseFingerprint(text) })
  }
  return cases
}

/** Erases every local case the erased record names, by id or fingerprint, and gives the ids it erased. */
export async function sweepErased(root: string): Promise<string[]> {
  const record = await readErased(root)
  if (record.case_id_digests.length + record.case_fingerprints.length === 0) return []
  const ids = new Set(record.case_id_digests)
  const prints = new Set(record.case_fingerprints)
  const swept: string[] = []
  for (const local of await localCases(root)) {
    if (!ids.has(caseIdDigest(local.id)) && !prints.has(local.fingerprint)) continue
    await eraseCase(root, local.id)
    swept.push(local.id)
  }
  return swept
}
