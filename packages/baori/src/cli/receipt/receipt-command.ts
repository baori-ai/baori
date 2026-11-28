/** baori receipt: writes the session receipt once, from the records, the cases and the grant (I14). */
import { access, mkdir, writeFile } from 'node:fs/promises'
import { join } from 'node:path'

import { checkReceipt, type Receipt } from '@baori/contract'

import type { Io } from '../io.js'
import {
  buildReceipt,
  receiptIdOf,
  receiptMarkdown,
  sessionChangeOf,
  sharedCopy,
  type SessionFacts,
} from '../../receipt/build.js'
import { attacksOf, casesOf } from '../../receipt/evidence.js'
import type { TestReport } from '../../case-test/report.js'
import type { GrantSummary, PaqadStageRecord, ReceiptSources } from '../../seams/ai-first.js'

/** What baori receipt was asked for. */
export interface ReceiptFlags {
  /** The person agreed to keep their name, time, usage and answers in the shared copy. */
  readonly shareDetails: boolean
}

/** What the command needs from outside, so the real wiring and the tests differ only here. */
export interface ReceiptSeams {
  readonly sources: ReceiptSources
  readonly report: () => Promise<TestReport | null>
  readonly facts: () => Promise<SessionFacts>
  readonly commit: () => Promise<string>
  readonly clock: () => Date
  /** Signs the private receipt's bytes into a DSSE envelope; absent means no receipt.dsse.json. */
  readonly sign?: ((bytes: string) => Promise<string>) | undefined
}

const exists = (file: string): Promise<boolean> =>
  access(file).then(
    () => true,
    () => false,
  )

/** The refusal a missing piece of evidence gives, or none. */
interface Found {
  readonly records: readonly PaqadStageRecord[]
  readonly change: string
  readonly report: TestReport
  readonly grant: GrantSummary
}
type Gathered = Found | { readonly refusal: string }

const missing = (what: string, next: string): { refusal: string } => ({
  refusal: `${what} ${next}`,
})

async function gather(cwd: string, seams: ReceiptSeams): Promise<Gathered> {
  const records = await seams.sources.paqadRecords(cwd)
  const change = sessionChangeOf(records)
  if (change === undefined)
    return missing(
      'There are no Paqad records for this session.',
      'Finish a build first, then run baori receipt.',
    )
  const report = await seams.report()
  if (report === null)
    return missing(
      'There is no test report for this session.',
      'Run baori test, then run baori receipt.',
    )
  const grant = await seams.sources.grant(cwd)
  if (grant === null)
    return missing(
      'There is no record of the grant you gave.',
      'Answer the grant question in your session, then run baori receipt.',
    )
  return { records, change, report, grant }
}

/** The private receipt and the copy that may be shared. */
interface Copies {
  readonly receipt: Receipt
  readonly shared: Receipt
}

/** Writes the private receipt exclusively (never over an existing one), then its shared copy and readable text. */
async function save(folder: string, copies: Copies, sign: ReceiptSeams['sign']): Promise<void> {
  const { receipt, shared } = copies
  await mkdir(folder, { recursive: true })
  const text = `${JSON.stringify(receipt, null, 2)}\n`
  await writeFile(join(folder, `${receipt.id}.json`), text, { flag: 'wx' })
  await writeFile(join(folder, `${receipt.id}.shared.json`), `${JSON.stringify(shared, null, 2)}\n`)
  await writeFile(join(folder, `${receipt.id}.md`), receiptMarkdown(shared))
  if (sign !== undefined) await writeFile(join(folder, `${receipt.id}.dsse.json`), await sign(text))
}

/** Builds both copies from what was gathered, or the sentence that says what is wrong. */
async function assemble(
  io: Io,
  seams: ReceiptSeams,
  input: { readonly found: Found; readonly shareDetails: boolean },
): Promise<Copies | string> {
  const { found, shareDetails } = input
  const files = await seams.sources.caseFiles(io.cwd)
  const receipt = buildReceipt(
    {
      id: receiptIdOf(found.change),
      asOf: seams.clock().toISOString(),
      commit: await seams.commit(),
      records: found.records,
      cases: await casesOf(io.cwd, files, found.report),
      attacks: attacksOf(found.report),
      grant: found.grant,
      facts: await seams.facts(),
    },
    found.change,
  )
  const shared = sharedCopy(receipt, shareDetails)
  for (const copy of [receipt, shared]) {
    const checked = checkReceipt(copy)
    if (!checked.ok) {
      const what = checked.problems.map((one) => one.message).join('; ')
      return `The receipt is not valid: ${what}. Fix the evidence it names, then run baori receipt again.`
    }
  }
  return { receipt, shared }
}

/** baori receipt. Never overwrites: a session that already has a receipt keeps it. */
export async function receiptCommand(
  flags: ReceiptFlags,
  io: Io,
  seams: ReceiptSeams,
): Promise<number> {
  const folder = join(io.cwd, '.baori', 'receipts')
  const found = await gather(io.cwd, seams)
  if ('refusal' in found) {
    io.err(found.refusal)
    return 1
  }
  const id = receiptIdOf(found.change)
  if (await exists(join(folder, `${id}.json`))) {
    io.out(
      `The receipt for this session already exists: .baori/receipts/${id}.json. It was not changed.`,
    )
    return 0
  }
  const made = await assemble(io, seams, { found, shareDetails: flags.shareDetails })
  if (typeof made === 'string') {
    io.err(made)
    return 1
  }
  await save(folder, made, seams.sign)
  io.out(`Wrote .baori/receipts/${id}.json. Result: ${made.receipt.result.replaceAll('_', ' ')}.`)
  io.out('proven on your laptop · verified when live')
  return 0
}
