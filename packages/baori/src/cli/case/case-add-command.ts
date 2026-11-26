import { appendFile, readFile } from 'node:fs/promises'
import { join, resolve } from 'node:path'
import { parseArgs } from 'node:util'

import type { CaseFile } from '@baori/contract'

import { createCaseFiles } from '../../case/case-store.js'
import { caseHosts, hasScrubHook, madeUpCaseSentence, type CaseHost } from '../../case/hosts.js'
import { newCaseId } from '../../case/new-id.js'
import { safeCaseYaml } from '../../case/safe-yaml.js'
import { badFlag } from '../../errors/cli.js'
import { casePathsOf, normalisedBytes } from '../../seams/case.js'
import type { Scanner } from '../../seams/scrub.js'
import type { Io } from '../io.js'

const usage = 'baori case:add <file> [--made-up-of <case id>] [--host claude|codex|gemini]'

/** What baori case:add was told. */
export interface CaseAddFlags {
  readonly file: string
  readonly madeUpOf?: string
  readonly host?: CaseHost
}

/** The boundaries of case:add: the scrub detectors and the clock. */
export interface CaseAddSeams {
  readonly scanner: Scanner
  readonly clock: () => Date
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

/** The case a person wrote, with the fields Baori fills in: id, schema version, doc type, record and time. */
function completed(value: unknown, flags: CaseAddFlags, now: Date): CaseFile {
  const written = typeof value === 'object' && value !== null ? value : {}
  const stamp = now.toISOString().replace(/\.\d+Z$/u, 'Z')
  const id = flags.madeUpOf ?? (written as { id?: string }).id ?? newCaseId(now)
  return {
    schema_version: '1.0.0',
    doc_type: 'baori.case',
    scrub: { scanned_at: stamp, scanner: scrubber, scanner_version: '1.0.0', replaced: [] },
    created_at: stamp,
    ...written,
    id,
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

/** What case:add says when a real case comes with no --host: Baori never guesses the host that scrubbed the words. */
export const hostNeededSentence =
  'Baori saves a real case only when it knows the agent host ran the scrub hook on your words. Run baori case:add again with --host claude, codex or gemini, or save a made-up copy with --made-up-of <case id>.'

/**
 * baori case:add: saves the real case under .baori/cases (git-ignored) or, with --made-up-of, the committed
 * made-up copy. A real case needs --host; a host with no scrub hook gets the sentence asking for a made-up case instead of a real save.
 */
export async function caseAddCommand(
  flags: CaseAddFlags,
  io: Io,
  seams: CaseAddSeams,
): Promise<number> {
  if (flags.madeUpOf === undefined && flags.host === undefined) {
    io.err(hostNeededSentence)
    return 1
  }
  if (flags.madeUpOf === undefined && flags.host !== undefined && !hasScrubHook(flags.host)) {
    io.err(madeUpCaseSentence)
    return 1
  }
  if (flags.madeUpOf !== undefined) casePathsOf(flags.madeUpOf)
  const text = await readFile(resolve(io.cwd, flags.file), 'utf8')
  normalisedBytes(text)
  const file = completed(safeCaseYaml(text), flags, seams.clock())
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
