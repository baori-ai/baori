/**
 * The real sources of baori receipt: the receipt files (Paqad's records, the grant, the cases), the report the last
 * baori test kept, the session facts written when the session ends (the plugin's Stop hook writes
 * .baori/session/facts.json) and the commit at HEAD. No sign seam: the receipt is signed only when a signer is given.
 */
import { readFile } from 'node:fs/promises'
import { join } from 'node:path'

import { savedReport } from '../../case-test/saved-report.js'
import type { SessionFacts } from '../../receipt/build.js'
import { fileReceiptSources } from '../../receipt/sources.js'
import { gitAt } from '../../release/source/git.js'
import { PhaseIFileError } from '../../state/state-error.js'
import type { ReceiptFlags, ReceiptSeams } from './receipt-command.js'

const sessionFactsPath: string = join('.baori', 'session', 'facts.json')

const noFacts = (): PhaseIFileError =>
  new PhaseIFileError(
    'receipt-facts-missing',
    'There are no session facts for this session.',
    'End the session so they are written, then run baori receipt.',
  )

/** The session facts written at session end, or a refusal that says how to get them. */
export async function sessionFactsOf(root: string): Promise<SessionFacts> {
  const value = await readFile(join(root, sessionFactsPath), 'utf8')
    .then((text) => JSON.parse(text) as unknown)
    .catch(() => undefined)
  if (typeof value === 'object' && value !== null && 'agent' in value) return value as SessionFacts
  throw noFacts()
}

/** The receipt seams of a project folder. */
export const receiptSeamsOf = (root: string): ReceiptSeams => ({
  sources: fileReceiptSources,
  report: () => savedReport(root),
  facts: () => sessionFactsOf(root),
  commit: () => Promise.resolve(gitAt(root).commit()),
  clock: () => new Date(),
})

/** baori receipt [--share-details]. */
export const receiptFlagsOf = (rest: readonly string[]): ReceiptFlags => ({
  shareDetails: rest.includes('--share-details'),
})
