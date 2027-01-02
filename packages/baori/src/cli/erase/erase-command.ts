import { parseArgs } from 'node:util'

import { badFlag } from '../../errors/cli.js'
import {
  eraseCaseOnServer,
  fingerprintOfCase,
  recordErased,
  type RemoteErase,
} from '../../erase/index.js'
import { readServerRecord } from '../../road/record.js'
import { casePathsOf } from '../../seams/case.js'
import type { Confirm } from '../connections/confirm.js'
import type { Io } from '../io.js'
import { eraseCase, type EraseReport } from './erase-case.js'

/** The usage of baori erase case, for its refusals and its help. */
export const usage = 'baori erase case <case id> [--env <name>] [--yes]'
const environmentName = /^[a-z0-9][a-z0-9-]{0,63}$/u

/** What baori erase was told. */
export interface EraseFlags {
  readonly id: string
  readonly yes: boolean
  /** The environment on the connected server; production unless named. */
  readonly environment?: string
}

/** The one person at the terminal who may say yes, and the road to the connected server when the CLI wires one. */
export interface EraseSeams {
  readonly confirm?: Confirm | undefined
  readonly remote?: Omit<RemoteErase, 'root' | 'environment' | 'say'>
}

/** The environment of an --env value: production unless named, a lowercase name of letters, digits and hyphens. */
export function environmentOf(value: unknown, usageLine: string): string {
  const environment = typeof value === 'string' ? value : 'production'
  if (!environmentName.test(environment))
    throw badFlag(
      `--env takes a lowercase name of letters, digits and hyphens, not ${environment}`,
      usageLine,
    )
  return environment
}

/** Reads the flags of baori erase: the word case, the case id, --env and --yes. */
export function eraseFlagsOf(args: readonly string[]): EraseFlags {
  const options = { yes: { type: 'boolean' }, env: { type: 'string' } } as const
  const parsed = parseArgs({ args: [...args], options, allowPositionals: true, strict: false })
  const unknown = Object.keys(parsed.values).find((name) => !(name in options))
  if (unknown !== undefined) throw badFlag(`baori erase has no flag --${unknown}`, usage)
  const [what, id, ...more] = parsed.positionals
  if (what !== 'case') throw badFlag('baori erase erases a case, and nothing else yet', usage)
  if (id === undefined) throw badFlag('baori erase case needs the case id', usage)
  if (more.length > 0) throw badFlag('baori erase case takes one case id', usage)
  const environment = environmentOf(parsed.values.env, usage)
  return { id, yes: parsed.values.yes === true, environment }
}

const historyNote =
  'Git history is not touched: if this case was ever committed or pushed, rewriting that history is your own step, for example with git filter-repo.'
const bundleNote =
  'The signed release bundles under .baori/ship, and wherever they were handed on, keep the case id and fingerprint, and the source archive of a source release keeps the made-up copy and case test as they were committed. Their bytes are signed, so erase leaves them; remove a release folder by hand when it must go.'

/** True once the person said yes: by --yes, or at the terminal's prompt. Without either, nothing is erased. */
export async function confirmedOnce(
  question: string,
  io: Io,
  asked: { readonly yes: boolean; readonly confirm?: Confirm | undefined },
): Promise<boolean> {
  const { yes, confirm } = asked
  if (yes) return true
  if (confirm === undefined) {
    io.err(`${question} Run it again with --yes to confirm.`)
    return false
  }
  if (await confirm(question)) return true
  io.err('Nothing was erased.')
  return false
}

/** Erases on the connected server first when the CLI wired the road, then on this laptop, and records the erase. */
async function eraseEverywhere(flags: EraseFlags, io: Io, seams: EraseSeams): Promise<EraseReport> {
  const fingerprint = await fingerprintOfCase(io.cwd, flags.id)
  if (seams.remote !== undefined) {
    const environment = flags.environment ?? 'production'
    const run = { ...seams.remote, root: io.cwd, environment, say: io.out }
    await eraseCaseOnServer(run, flags.id, fingerprint)
  }
  const report = await eraseCase(io.cwd, flags.id)
  await recordErased(io.cwd, {
    case_ids: [flags.id],
    ...(fingerprint === undefined ? {} : { case_fingerprints: [fingerprint] }),
  })
  return report
}

const outcomeOf = (id: string, { removed, froze, stillNaming }: EraseReport): string =>
  removed.length + stillNaming.length === 0 && !froze
    ? `No file outside signed releases names case ${id}, so nothing was removed.`
    : `Erased case ${id}: ${String(removed.length)} files removed.`

/** baori erase case: removes the case and everything naming it, then says what it removed and what it could not. */
export async function eraseCommand(
  flags: EraseFlags,
  io: Io,
  seams: EraseSeams = {},
): Promise<number> {
  casePathsOf(flags.id)
  const connected = seams.remote !== undefined && (await readServerRecord(io.cwd)) !== undefined
  const where = connected ? ' here and on the connected server' : ''
  const question = `This permanently deletes case ${flags.id} and every test, eval, fixture and receipt naming it${where}.`
  if (!(await confirmedOnce(question, io, { yes: flags.yes, confirm: seams.confirm }))) return 1
  const report = await eraseEverywhere(flags, io, seams)
  for (const path of report.removed) io.out(`Removed ${path}`)
  if (report.froze) io.out('Removed its entry in .baori/frozen.json')
  io.out(outcomeOf(flags.id, report))
  io.out(historyNote)
  for (const path of report.inBundles) io.out(`A signed release still names the case: ${path}`)
  io.out(bundleNote)
  if (report.stillNaming.length === 0) return 0
  for (const path of report.stillNaming) io.err(`Still names the case: ${path}`)
  io.err(
    'The files above are not tests, evals, fixtures or receipts naming this case alone, or are build output, so they were left alone. Remove the id from each by hand, or rebuild, then run baori erase again to check.',
  )
  return 1
}
