import { existsSync } from 'node:fs'
import { join } from 'node:path'
import { parseArgs } from 'node:util'

import { stringify } from 'yaml'

import { checkCaseFile, type CaseFile } from '@baori/contract'

import { newCaseId } from '../../case/new-id.js'
import { evalFolderOf } from '../../case-test/evals/eval-cases.js'
import { fitSchema } from '../../case-test/evals/fit-schema.js'
import { scrubInput } from '../../case-test/evals/scrub-input.js'
import { badFlag } from '../../errors/cli.js'
import { captureRefused, evalUnknownAgent } from '../../errors/make/evals.js'
import { loadProject } from '../../project/load-project.js'
import { caseScanFailed } from '../../seams/errors.js'
import { guardHeaders, sentenceIn } from '../guard/guard-call.js'
import type { Io } from '../io.js'
import { requireProject, writeNew } from '../make/project/write-new.js'
import type { CaseAddSeams } from './case-add-command.js'

/** The usage of baori eval:capture, for its refusals and its help. */
export const usage =
  'baori eval:capture <run id> --url <the guard of the run> [--key <a key that may read the run>]'

/** The run to capture, and the guard that keeps it. */
export interface CaptureFlags {
  readonly run: string
  readonly url: string
  readonly key?: string
}

interface RunAnswer {
  readonly run: { readonly agent: string; readonly status: string; readonly input?: unknown }
  readonly plan?: { readonly input?: unknown }
}

/** Reads the flags of baori eval:capture. */
export function captureFlagsOf(args: readonly string[]): CaptureFlags {
  const options = { url: { type: 'string' }, key: { type: 'string' } } as const
  const parse = () => {
    try {
      return parseArgs({ args: [...args], options, allowPositionals: true })
    } catch {
      throw badFlag('baori eval:capture takes a run id, --url and --key only', usage)
    }
  }
  const { positionals, values } = parse()
  const [run = '', ...more] = positionals
  if (!/^[A-Za-z0-9_-]{1,64}$/u.test(run) || more.length > 0)
    throw badFlag('baori eval:capture needs the id of one run', usage)
  const { url, key } = values
  if (url === undefined || !URL.canParse(url))
    throw badFlag('baori eval:capture needs --url with the address of the guard', usage)
  return { run, url, ...(key === undefined ? {} : { key }) }
}

async function runOf({ run, url, key }: CaptureFlags): Promise<RunAnswer> {
  const answer = await fetch(new URL(`/api/runs/${run}`, url), {
    headers: guardHeaders(key),
  }).catch(() => {
    const next = 'Start that guard, or pass the address of the one that keeps the run to --url.'
    throw captureRefused(run, `could not be read, as nothing answers at ${url}`, next)
  })
  if (answer.ok) return (await answer.json()) as RunAnswer
  if (answer.status === 404)
    throw captureRefused(run, 'is not known to this guard', 'Check the id and --url.')
  const said = sentenceIn(await answer.json().catch(() => undefined))
  const why = `was not given by the guard, which answered ${String(answer.status)}`
  throw captureRefused(run, why, said ?? 'Check --url and --key.')
}

/** Refuses a run that is no failed one, and gives the input of one that is. */
function failedInput(id: string, { run }: RunAnswer): Record<string, unknown> {
  if (run.status === 'completed')
    throw captureRefused(id, 'did not fail', 'Write a case for it with baori make:eval.')
  if (run.status !== 'failed')
    throw captureRefused(id, `has not failed, it is ${run.status}`, 'Capture it once it failed.')
  if (typeof run.input !== 'object' || run.input === null)
    throw captureRefused(
      id,
      'was erased and holds no input any more',
      'Write a made-up case with baori make:eval.',
    )
  return run.input as Record<string, unknown>
}

/** The input schema of the run's own plan, which says what is personal; without it nothing is written. */
function schemaOf(id: string, { plan }: RunAnswer): Record<string, unknown> {
  const schema: unknown = plan?.input
  if (typeof schema === 'object' && schema !== null) return schema as Record<string, unknown>
  throw captureRefused(
    id,
    'came without the input schema of its plan, so nothing says which values are personal',
    'Write a made-up case with baori make:eval.',
  )
}

interface Captured {
  readonly file: CaseFile
  /** The fields of the input a person fills in, each with what its schema wants. */
  readonly left: readonly string[]
}

/**
 * The scrubbed case of a failed run, scanned once more as every saved case is and checked. The scan comes before the
 * made-up values are made to fit, as it cannot know that a sample address is nobody's.
 */
function caseOf(flags: CaptureFlags, answer: RunAnswer, seams: CaseAddSeams): Captured {
  const { agent } = answer.run
  const schema = schemaOf(flags.run, answer)
  const { input: clean, replaced } = scrubInput(
    failedInput(flags.run, answer),
    schema,
    seams.scanner,
  )
  const { kinds } = seams.scanner(stringify({ agent, input: clean }, { lineWidth: 0 }))
  if (kinds.length > 0) throw caseScanFailed(kinds)
  const { input, left } = fitSchema(clean, schema)
  const now = seams.clock()
  const stamp = now.toISOString().replace(/\.\d+Z$/u, 'Z')
  const checked = checkCaseFile({
    schema_version: '1.0.0',
    doc_type: 'baori.case',
    id: newCaseId(now),
    agent,
    summary: `Captured from a run of ${agent} that failed.`,
    input,
    expected: { outcome: 'The run finishes.' },
    scrub: { scanned_at: stamp, scanner: 'baori-scrub', scanner_version: '1.0.0', replaced },
    created_at: stamp,
  })
  if (!checked.ok)
    throw captureRefused(
      flags.run,
      `gives no valid case (${checked.problems[0]?.message ?? ''})`,
      'Write a case for it with baori make:eval.',
    )
  return { file: checked.value, left }
}

/**
 * baori eval:capture: turns one failed run into an eval case of its agent. What the plan marks personal or secret and
 * what the scrub detectors find is replaced; the detectors know no names, so a person reads the case before it is
 * committed. A run captured before keeps the case it has, edited or not.
 */
export async function evalCaptureCommand(
  flags: CaptureFlags,
  io: Io,
  seams: CaseAddSeams,
): Promise<number> {
  requireProject(io.cwd, 'eval:capture')
  const answer = await runOf(flags)
  const { agent } = answer.run
  const project = await loadProject(io.cwd)
  if (!project.agents.includes(agent)) throw evalUnknownAgent(agent, project.agents)
  const file = join(evalFolderOf(agent, project.manifest(agent)), `run-${flags.run}.yaml`)
  if (existsSync(join(io.cwd, file)))
    throw captureRefused(
      flags.run,
      `was captured before, in ${file}`,
      'Edit that case, or remove it to capture the run again.',
    )
  const { file: captured, left } = caseOf(flags, answer, seams)
  const text = stringify(captured, { lineWidth: 0 })
  writeNew(io.cwd, { command: 'eval:capture', files: { [file]: text } })
  io.out(`Wrote ${file}`)
  io.out('Before you commit it, check:')
  io.out('  1. No name of a real person or company is left in the input. Baori cannot find names.')
  io.out('  2. The input still shows what went wrong; its personal values are made up now.')
  io.out('  3. expected says what should have happened, such as refused: true.')
  if (left.length > 0)
    io.out(`  4. No made-up value fits these fields. Fill them in: ${left.join('; ')}.`)
  io.out(`Next: npx baori test --evals --agent ${agent}`)
  return 0
}
