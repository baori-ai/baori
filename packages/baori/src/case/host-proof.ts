/**
 * The proof a real case needs (issue 196): the host says beside the call which session it comes from, and the scrub hook
 * left a mark for that session under an hour ago. What the AI can write, the arguments of the tool and the case file,
 * is no part of it. The refusal names the link that failed.
 */
import type { CaseFile } from '@baori/contract'

import { hostOfClient, hostSwitches, madeUpCaseSentence, type HostSwitches } from './hosts.js'
import { fileSessionMarks, type SessionMarks } from './session-marks.js'

/** What the host says of itself beside a tool call, where no argument can set it. */
export interface CaseCaller {
  /** The name the client gave when it connected. */
  readonly client?: string | undefined
  readonly sessionId?: string | undefined
}

/** What the proof is checked with. */
export interface ProofSeams {
  readonly clock: () => Date
  readonly marks?: SessionMarks | undefined
  readonly switches?: HostSwitches | undefined
}

/** The proof as the saved case records it. */
export type CaseProof = NonNullable<CaseFile['proof']>

/** The proof of a caller, or the one sentence that says why there is none. */
export type Proven = { readonly proof: CaseProof } | { readonly refusal: string }

const hour = 60 * 60 * 1000

const noSession =
  'This AI tool did not say which session the case comes from, so it was not saved. Make the case up and save it with --made-up-of <case id>.'
const noMark =
  'Baori has no proof that its scrub hook ran in this session, so the case was not saved. Approve the Baori plugin hooks, send one message, then save the case again. After an update of the plugin, review its hooks again.'
const oldMark =
  'The scrub hook last read a message of this session more than an hour ago, so the case was not saved. Send a message, then save the case again.'

/** A time as the case file holds it: UTC, to the second. */
export const stampOf = (time: Date): string => time.toISOString().replace(/\.\d+Z$/u, 'Z')

/** Whether a mark is fresh, or the sentence that says what is wrong with it. One dated in the future is no mark. */
function markProblem(readAt: Date | undefined, now: Date): string | undefined {
  const age = readAt === undefined ? -1 : now.getTime() - readAt.getTime()
  if (age < 0) return noMark
  return age >= hour ? oldMark : undefined
}

/** Checks the host, its switch, the session id and the mark, in that order. */
export function proofOf({ client, sessionId = '' }: CaseCaller, seams: ProofSeams): Proven {
  const host = hostOfClient(client)
  if (host === undefined || !(seams.switches ?? hostSwitches)[host])
    return { refusal: madeUpCaseSentence }
  if (sessionId === '') return { refusal: noSession }
  const readAt = (seams.marks ?? fileSessionMarks()).readAt(sessionId)
  const problem = markProblem(readAt, seams.clock())
  if (readAt === undefined || problem !== undefined) return { refusal: problem ?? noMark }
  return { proof: { kind: 'scrub_hook_mark', hook_read_at: stampOf(readAt), host } }
}
