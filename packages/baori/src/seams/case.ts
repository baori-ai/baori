/**
 * The case seam: where the case files of a project live, the normalised bytes and fingerprint of a case, the freeze
 * record, and the CaseFiles interface the case commands, the frozen test and release build against.
 */
import { createHash } from 'node:crypto'
import { readFile } from 'node:fs/promises'
import { join } from 'node:path'

import type { CaseFile } from '@baori/contract'

import { caseNotFound, caseYamlUnsafe, frozenRecordBroken } from './errors.js'

/** The real case, git-ignored, or the committed made-up copy with the same shape and invented details. */
type CaseCopy = 'real' | 'made-up'

/** The files of one case, relative to the project folder. */
export interface CasePaths {
  readonly real: string
  readonly madeUp: string
  readonly caseTest: string
}

/** The freeze record, relative to the project folder. */
export const frozenPath = '.baori/frozen.json'

const caseIdPattern = /^C-[0-7][0-9A-HJKMNP-TV-Z]{25}$/
const digestPattern = /^sha256:[0-9a-f]{64}$/

/** The paths of a case by id. Refuses an id that is not C- and an uppercase ULID, so no path leaves its folder. */
export function casePathsOf(id: string): CasePaths {
  if (!caseIdPattern.test(id)) throw caseNotFound(id)
  return {
    real: `.baori/cases/${id}.yaml`,
    madeUp: `tests/cases/${id}.made-up.yaml`,
    caseTest: `tests/cases/${id}.case-test.json`,
  }
}

/** The UTF-8 bytes of a case as it is fingerprinted. Refuses a byte-order mark, a CR and text that is not UTF-8. */
export function normalisedBytes(text: string): Uint8Array {
  if (text.startsWith('\uFEFF')) throw caseYamlUnsafe('starts with a byte-order mark')
  if (text.includes('\r')) throw caseYamlUnsafe('has a CR line ending')
  if (/\p{Cs}/u.test(text)) throw caseYamlUnsafe('holds text that is not valid UTF-8')
  return new TextEncoder().encode(text)
}

/** The proof block as Baori writes it, at the very end of a case: how the save was proven, not what the case says. */
const proofBlock = /(?<=\n)proof:\n {2}kind: \w+\n {2}hook_read_at: [0-9TZ:-]+\n {2}host: \w+\n$/u

/** The case fingerprint: sha256: and the lowercase hex of sha256 over the normalised bytes, without the proof block. */
export function caseFingerprint(text: string): string {
  const bytes = normalisedBytes(text.replace(proofBlock, ''))
  return `sha256:${createHash('sha256').update(bytes).digest('hex')}`
}

/**
 * One frozen case: the fingerprint of the real case, the digest of its case test and the fingerprint of the
 * committed made-up copy, so the copy a fresh clone and the release gate run on cannot change after the freeze.
 */
interface FrozenCase {
  readonly fingerprint: string
  readonly case_test: string
  readonly made_up: string
}

/** The freeze record, .baori/frozen.json: every frozen case by id. */
export interface FrozenRecord {
  readonly cases: Readonly<Record<string, FrozenCase>>
}

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const isFrozenCase = (value: unknown): value is FrozenCase =>
  isRecord(value) &&
  Object.keys(value).length === 3 &&
  [value.fingerprint, value.case_test, value.made_up].every(
    (digest) => typeof digest === 'string' && digestPattern.test(digest),
  )

const recordOf = (value: unknown): FrozenRecord => {
  if (!isRecord(value) || Object.keys(value).length !== 1 || !isRecord(value.cases))
    throw frozenRecordBroken('it is not an object holding only cases')
  for (const [id, entry] of Object.entries(value.cases)) {
    if (!caseIdPattern.test(id) || !isFrozenCase(entry))
      throw frozenRecordBroken(
        'a case entry is not a case id with fingerprint, case_test and made_up digests',
      )
  }
  return { cases: value.cases as Record<string, FrozenCase> }
}

const textOf = async (file: string): Promise<string | undefined> => {
  try {
    return await readFile(file, 'utf8')
  } catch (error) {
    const code = (error as NodeJS.ErrnoException).code ?? 'an unknown error'
    if (code === 'ENOENT') return undefined
    throw frozenRecordBroken(`reading it failed with ${code}`)
  }
}

/** Reads the freeze record of a project. No file means nothing is frozen; a broken file is refused, never ignored. */
export async function readFrozen(root: string): Promise<FrozenRecord> {
  const text = await textOf(join(root, frozenPath))
  if (text === undefined) return { cases: {} }
  try {
    return recordOf(JSON.parse(text))
  } catch (error) {
    if (error instanceof SyntaxError) throw frozenRecordBroken('it is not JSON')
    throw error
  }
}

/** Reads and saves the case files of one project; every read and save goes through it. */
export interface CaseFiles {
  /** Reads and checks one case. Refuses case-not-found and case-yaml-unsafe. */
  read(id: string, copy: CaseCopy): Promise<CaseFile>
  /** Scans, checks and saves one case. Refuses case-scan-failed, case-yaml-unsafe and case-frozen, writing nothing. */
  save(file: CaseFile, copy: CaseCopy): Promise<void>
}
