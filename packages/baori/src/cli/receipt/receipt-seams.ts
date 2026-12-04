/**
 * The real sources of baori receipt: the receipt files (Paqad's records, the grant, the cases), the report the last
 * baori test kept, the session facts and the commit at HEAD. No sign seam: the receipt is signed only when a signer is
 * given.
 *
 * No hook writes the session facts: a hook cannot know the calls, the rules or what was held (P2-10). The AI supplies
 * them through the MCP tool session_receipt_save, which runs this command with those facts. Run by hand, baori receipt
 * reads them from .baori/session/facts.json.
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
    'End the session by asking your AI to call session_receipt_save, which makes the receipt from its facts.',
  )

/** The session facts kept in .baori/session/facts.json, or a refusal that says how to get them. */
export async function sessionFactsOf(root: string): Promise<SessionFacts> {
  const value = await readFile(join(root, sessionFactsPath), 'utf8')
    .then((text) => JSON.parse(text) as unknown)
    .catch(() => undefined)
  if (typeof value === 'object' && value !== null && 'agent' in value) return value as SessionFacts
  throw noFacts()
}

/** The receipt seams of a project folder; the facts the AI gave through session_receipt_save when given. */
export const receiptSeamsOf = (root: string, facts?: SessionFacts): ReceiptSeams => ({
  sources: fileReceiptSources,
  report: () => savedReport(root),
  facts: () => (facts === undefined ? sessionFactsOf(root) : Promise.resolve(facts)),
  commit: () => Promise.resolve(gitAt(root).commit()),
  clock: () => new Date(),
})

/** baori receipt [--share-details]. */
export const receiptFlagsOf = (rest: readonly string[]): ReceiptFlags => ({
  shareDetails: rest.includes('--share-details'),
})
