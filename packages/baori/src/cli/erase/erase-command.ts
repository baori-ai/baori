import { parseArgs } from 'node:util'

import { badFlag } from '../../errors/cli.js'
import { casePathsOf } from '../../seams/case.js'
import type { Confirm } from '../connections/confirm.js'
import type { Io } from '../io.js'
import { eraseCase } from './erase-case.js'

const usage = 'baori erase case <case id> [--yes]'

/** What baori erase was told. */
export interface EraseFlags {
  readonly id: string
  readonly yes: boolean
}

/** The one person at the terminal who may say yes, when there is a terminal. */
export interface EraseSeams {
  readonly confirm?: Confirm | undefined
}

/** Reads the flags of baori erase: the word case, the case id and --yes. */
export function eraseFlagsOf(args: readonly string[]): EraseFlags {
  const options = { yes: { type: 'boolean' } } as const
  const parsed = parseArgs({ args: [...args], options, allowPositionals: true, strict: false })
  const unknown = Object.keys(parsed.values).find((name) => !(name in options))
  if (unknown !== undefined) throw badFlag(`baori erase has no flag --${unknown}`, usage)
  const [what, id, ...more] = parsed.positionals
  if (what !== 'case') throw badFlag('baori erase erases a case, and nothing else yet', usage)
  if (id === undefined) throw badFlag('baori erase case needs the case id', usage)
  if (more.length > 0) throw badFlag('baori erase case takes one case id', usage)
  return { id, yes: parsed.values.yes === true }
}

const historyNote =
  'Git history is not touched: if this case was ever committed or pushed, rewriting that history is your own step, for example with git filter-repo.'
const bundleNote =
  'The signed release bundles under .baori/ship, and wherever they were handed on, keep the case id and fingerprint, and the source archive of a source release keeps the made-up copy and case test as they were committed. Their bytes are signed, so erase leaves them; remove a release folder by hand when it must go.'

/** baori erase case: removes the case and everything naming it, then says what it removed and what it could not. */
export async function eraseCommand(
  flags: EraseFlags,
  io: Io,
  seams: EraseSeams = {},
): Promise<number> {
  casePathsOf(flags.id)
  if (!flags.yes) {
    const question = `This permanently deletes case ${flags.id} and every test, eval, fixture and receipt naming it.`
    if (seams.confirm === undefined) {
      io.err(`${question} Run it again with --yes to confirm.`)
      return 1
    }
    if (!(await seams.confirm(question))) {
      io.err('Nothing was erased.')
      return 1
    }
  }
  const report = await eraseCase(io.cwd, flags.id)
  for (const path of report.removed) io.out(`Removed ${path}`)
  if (report.froze) io.out('Removed its entry in .baori/frozen.json')
  io.out(`Erased case ${flags.id}: ${String(report.removed.length)} files removed.`)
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
