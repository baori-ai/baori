import { appendFile, readFile } from 'node:fs/promises'
import { join, resolve } from 'node:path'
import { parseArgs } from 'node:util'

import type { CaseFile } from '@baori/contract'

import { createCaseFiles } from '../../case/case-store.js'
import {
  proofOf,
  stampOf,
  type CaseCaller,
  type CaseProof,
  type ProofSeams,
} from '../../case/host-proof.js'
import { caseHosts, madeUpCaseSentence, type CaseHost } from '../../case/hosts.js'
import { newCaseId } from '../../case/new-id.js'
import { safeCaseYaml } from '../../case/safe-yaml.js'
import { badFlag } from '../../errors/cli.js'
import { casePathsOf, normalisedBytes } from '../../seams/case.js'
import type { Scanner } from '../../seams/scrub.js'
import type { Io } from '../io.js'

/** The usage of baori case:add, for its refusals and its help. */
export const usage = 'baori case:add <file> [--made-up-of <case id>] [--host claude|codex|gemini]'

/** What baori case:add was told. */
export interface CaseAddFlags {
  readonly file: string
  readonly madeUpOf?: string
  readonly host?: CaseHost
}

/** The boundaries of case:add: the scrub detectors, the clock and what the proof of a real case is checked with. */
export interface CaseAddSeams extends ProofSeams {
  readonly scanner: Scanner
  /** What the host said of itself beside a call of case_save. A terminal has none, and no flag sets it. */
  readonly caller?: CaseCaller | undefined
}

const scrubber = 'baori-scrub'

/** The host --host names, or nothing when the flag is not given. */
function hostOf(given: string | boolean | undefined): CaseHost | undefined {
  if (given === undefined) return undefined
  if (typeof given !== 'string' || !(caseHosts as readonly string[]).includes(given))
    throw badFlag('--host takes claude, codex or gemini', usage)
  return given as CaseHost
}

/** Reads the flags of baori case:add. */
export function caseAddFlagsOf(args: readonly string[]): CaseAddFlags {
  const options = { 'made-up-of': { type: 'string' }, host: { type: 'string' } } as const
  const parsed = parseArgs({ args: [...args], options, allowPositionals: true, strict: false })
  const unknown = Object.keys(parsed.values).find((name) => !(name in options))
  if (unknown !== undefined) throw badFlag(`baori case:add has no flag --${unknown}`, usage)
  const [file, ...more] = parsed.positionals
  if (file === undefined) throw badFlag('baori case:add needs the file that holds the case', usage)
  if (more.length > 0) throw badFlag('baori case:add takes one file', usage)
  const host = hostOf(parsed.values.host)
  const madeUpOf = parsed.values['made-up-of']
  if (madeUpOf !== undefined && typeof madeUpOf !== 'string')
    throw badFlag('--made-up-of takes a case id', usage)
  return {
    file,
    ...(host === undefined ? {} : { host }),
    ...(madeUpOf === undefined ? {} : { madeUpOf }),
  }
}

/**
 * The case a person wrote, with the fields Baori fills in: id, schema version, doc type and time. The record of the scan
 * and the proof are Baori's own, so they come after the fields of the file, which cannot set them.
 */
function completed(
  value: unknown,
  flags: CaseAddFlags,
  { now, proof }: { readonly now: Date; readonly proof: CaseProof | undefined },
): CaseFile {
  const written = typeof value === 'object' && value !== null ? value : {}
  const fields: { id?: unknown; proof?: unknown } = { ...written }
  delete fields.proof
  const stamp = stampOf(now)
  return {
    schema_version: '1.0.0',
    doc_type: 'baori.case',
    created_at: stamp,
    ...fields,
    id: flags.madeUpOf ?? fields.id ?? newCaseId(now),
    scrub: { scanned_at: stamp, scanner: scrubber, scanner_version: '1.0.0', replaced: [] },
    ...(proof === undefined ? {} : { proof }),
  } as unknown as CaseFile
}

/** Keeps the real cases out of git: adds .baori/cases/ to the project's .gitignore when it is not there. */
async function ignoreRealCases(root: string): Promise<void> {
  const path = join(root, '.gitignore')
  const text = await readFile(path, 'utf8').catch(() => '')
  if (/^\/?\.baori\/cases\/?$/mu.test(text)) return
  const lead = text === '' || text.endsWith('\n') ? '' : '\n'
  await appendFile(path, `${lead}.baori/cases/\n`)
}

/** What baori case:add says to a real case: in a terminal nothing shows which session the words come from. */
export const caseSaveSentence =
  'baori case:add saves no real case, as it cannot tell which session the words come from. Save it with the tool case_save in a session with the Baori plugin, or save a made-up copy with --made-up-of <case id>.'

/** The proof of a real case, or the sentence that refuses it. A made-up copy needs none and gets none. */
function provenOf(
  flags: CaseAddFlags,
  seams: CaseAddSeams,
): { readonly proof?: CaseProof; readonly refusal?: string } {
  if (flags.madeUpOf !== undefined) return {}
  if (seams.caller !== undefined) return proofOf(seams.caller, seams)
  return { refusal: flags.host === 'gemini' ? madeUpCaseSentence : caseSaveSentence }
}

/**
 * baori case:add and the tool case_save: save the real case under .baori/cases (git-ignored) or, with --made-up-of, the
 * committed made-up copy. A real case needs the proof of the scrub hook, which only a call of case_save can carry; else
 * one sentence says what is missing and nothing is saved. --host gives no right to anything.
 */
export async function caseAddCommand(
  flags: CaseAddFlags,
  io: Io,
  seams: CaseAddSeams,
): Promise<number> {
  const { proof, refusal } = provenOf(flags, seams)
  if (refusal !== undefined) {
    io.err(refusal)
    return 1
  }
  if (flags.madeUpOf !== undefined) casePathsOf(flags.madeUpOf)
  const text = await readFile(resolve(io.cwd, flags.file), 'utf8')
  normalisedBytes(text)
  const file = completed(safeCaseYaml(text), flags, { now: seams.clock(), proof })
  const copy = flags.madeUpOf === undefined ? 'real' : 'made-up'
  await createCaseFiles({ root: io.cwd, scanner: seams.scanner }).save(file, copy)
  const paths = casePathsOf(file.id)
  if (copy === 'real') {
    await ignoreRealCases(io.cwd)
    io.out(`Saved case ${file.id} in ${paths.real}. It stays out of git.`)
  } else {
    io.out(
      `Saved the made-up copy of case ${file.id} in ${paths.madeUp}. Commit it with your tests.`,
    )
  }
  return 0
}
