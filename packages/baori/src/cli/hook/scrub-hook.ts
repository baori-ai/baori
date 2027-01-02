/** The scrub hook: blocks a prompt with structured identifiers before the model sees it, and asks once about names. */
import { fileAskedStore } from './asked-store.js'
import type { AskedStore } from './asked-store.js'
import type { SessionMarks } from '../../case/session-marks.js'
import { readPromptInput, type PromptInput } from './prompt-input.js'
import { blockCopy, mayHoldNames, namesQuestion, scanText } from '../../scrub/index.js'
import type { ScanKind, Scanner } from '../../seams/scrub.js'

/** What the hook does with one prompt: the text to print and the exit code. A clean prompt prints nothing. */
export interface HookOutcome {
  readonly stdout: string
  readonly code: 0
}

/** The kinds that block on their own. A date alone is common in honest prompts, and names are asked about, not found. */
const blocking: ReadonlySet<ScanKind> = new Set([
  'email',
  'phone',
  'address',
  'account_id',
  'order_id',
  'iban',
  'national_id',
  'ip_address',
  'other',
])

const block = (reason: string): HookOutcome => ({
  stdout: `${JSON.stringify({ decision: 'block', reason })}\n`,
  code: 0,
})

/** Settings of one run; each is swappable for tests. */
export interface HookSettings {
  readonly scanner?: Scanner
  readonly store?: AskedStore
  /** Where the hook leaves its mark for the session; with none given it leaves none. */
  readonly marks?: SessionMarks
  readonly clock?: () => Date
}

/** Decides on one message. */
function decided(input: PromptInput, settings: HookSettings): HookOutcome {
  const found = (settings.scanner ?? scanText)(input.prompt)
  if (found.kinds.some(({ kind }) => blocking.has(kind))) return block(blockCopy(found))
  const store = settings.store ?? fileAskedStore()
  if (input.sessionId === '' || store.asked(input.sessionId) || !mayHoldNames(input.prompt)) {
    return { stdout: '', code: 0 }
  }
  store.mark(input.sessionId)
  return block(namesQuestion)
}

/**
 * Decides one hook call from its stdin text. The prompt text is never written to stdout or stderr. The mark comes after
 * the decision, so it cannot change it, and it is left for a stopped message too: the hook read that one as well.
 */
export function scrubHook(stdin: string, settings: HookSettings = {}): HookOutcome {
  const input = readPromptInput(stdin)
  if (!input) {
    return block(
      'I could not read that message, so I stopped it to be safe. Send it again, and if it keeps happening check that the Baori plugin is up to date.',
    )
  }
  const outcome = decided(input, settings)
  settings.marks?.renew(input.sessionId, (settings.clock ?? (() => new Date()))())
  return outcome
}
