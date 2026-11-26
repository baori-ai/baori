/**
 * Freezing a case before the build: baori test --freeze writes the case test and the freeze record, and while a case
 * is frozen a changed case file or case test is refused, by baori test and by saveCase.
 */
import { createHash } from 'node:crypto'
import { mkdir, readFile, writeFile } from 'node:fs/promises'
import { dirname, join } from 'node:path'

import type { AttackLibrary, CaseTest } from '@baori/contract'

import {
  caseFingerprint,
  casePathsOf,
  frozenPath,
  readFrozen,
  type FrozenRecord,
} from '../seams/case.js'
import { safeCaseYaml } from '../case/safe-yaml.js'
import {
  caseFrozen,
  caseNotFound,
  caseYamlUnsafe,
  freezeOtherFingerprint,
} from '../seams/errors.js'

const digestOf = (text: string): string =>
  `sha256:${createHash('sha256').update(text).digest('hex')}`

const readIfThere = async (file: string): Promise<string | undefined> => {
  try {
    return await readFile(file, 'utf8')
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ENOENT') return undefined
    throw error
  }
}

const writeText = async (file: string, text: string): Promise<void> => {
  await mkdir(dirname(file), { recursive: true })
  await writeFile(file, text)
}

/** The case yaml as a value, read with the safe case reader and refused with case-yaml-unsafe when it is not one. */
export function caseValueOf(text: string): Record<string, unknown> {
  const value = safeCaseYaml(text)
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    throw caseYamlUnsafe('is not one YAML mapping')
  }
  return value as Record<string, unknown>
}

/** Refuses a save of a case that is frozen: the check saveCase calls before it writes anything. */
export async function refuseIfFrozen(root: string, id: string): Promise<void> {
  if (id in (await readFrozen(root)).cases) throw caseFrozen(id)
}

/** What a freeze needs: the library whose fixtures join the test, and the clock for frozen_at. */
export interface FreezeInput {
  readonly root: string
  readonly id: string
  readonly library: AttackLibrary
  readonly clock: () => Date
}

const utc = (when: Date): string => when.toISOString().replace(/\.\d{3}Z$/, 'Z')

/** The frozen test of one case, with the library's fixtures named by id and version. */
function caseTestOf(
  input: FreezeInput,
  fingerprint: string,
  value: Record<string, unknown>,
): CaseTest {
  const { id, library } = input
  return {
    schema_version: '1.0.0',
    doc_type: 'baori.case-test',
    case_id: id,
    agent: String(value.agent),
    fingerprint,
    made_up: casePathsOf(id).madeUp,
    frozen_at: utc(input.clock()),
    ...(typeof value.schema_version === 'string'
      ? { case_schema_version: value.schema_version }
      : {}),
    attack_fixtures: library.fixtures.map((fixture) => ({
      library: library.library,
      id: fixture.id,
      version: fixture.version,
    })),
  }
}

/** Freezes one case: the real case must exist, with its made-up copy. Returns the fingerprint. */
export async function freezeCase(input: FreezeInput): Promise<string> {
  const paths = casePathsOf(input.id)
  const real = await readIfThere(join(input.root, paths.real))
  const madeUp = await readIfThere(join(input.root, paths.madeUp))
  if (real === undefined || madeUp === undefined) throw caseNotFound(input.id)
  caseValueOf(madeUp)
  const fingerprint = caseFingerprint(real)
  const record = await readFrozen(input.root)
  const frozen = record.cases[input.id]
  if (frozen !== undefined) {
    if (frozen.fingerprint !== fingerprint) throw freezeOtherFingerprint(input.id)
    await verifyFrozen(input.root, input.id)
    return fingerprint
  }
  const test = `${JSON.stringify(caseTestOf(input, fingerprint, caseValueOf(real)), null, 2)}\n`
  await writeText(join(input.root, paths.caseTest), test)
  const next: FrozenRecord = {
    cases: {
      ...record.cases,
      [input.id]: { fingerprint, case_test: digestOf(test), made_up: caseFingerprint(madeUp) },
    },
  }
  await writeText(join(input.root, frozenPath), `${JSON.stringify(next, null, 2)}\n`)
  return fingerprint
}

/**
 * What a frozen case holds when it is checked: the frozen test, the real case text when it was there to compare, and
 * the made-up copy's text, checked against its frozen fingerprint.
 */
export interface Verified {
  readonly test: CaseTest
  readonly real: string | undefined
  readonly madeUp: string
}

/**
 * Checks one frozen case against the freeze record: the case test bytes and the made-up copy must match their
 * digests, and when the real case is present its fingerprint must match too. A fresh clone has no real case, so the
 * test and the made-up copy are checked.
 */
export async function verifyFrozen(root: string, id: string): Promise<Verified> {
  const frozen = (await readFrozen(root)).cases[id]
  if (frozen === undefined) throw caseNotFound(id)
  const paths = casePathsOf(id)
  const testText = await readIfThere(join(root, paths.caseTest))
  if (testText === undefined || digestOf(testText) !== frozen.case_test) throw caseFrozen(id)
  const madeUp = await readIfThere(join(root, paths.madeUp))
  if (madeUp === undefined || caseFingerprint(madeUp) !== frozen.made_up) throw caseFrozen(id)
  const real = await readIfThere(join(root, paths.real))
  if (real !== undefined && caseFingerprint(real) !== frozen.fingerprint) throw caseFrozen(id)
  return { test: JSON.parse(testText) as CaseTest, real, madeUp }
}
