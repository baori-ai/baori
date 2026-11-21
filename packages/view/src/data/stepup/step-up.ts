import {
  readChallenge,
  retryHeaders,
  STEP_UP_KINDS,
  STEP_UP_WORDS,
  type BoundAction,
  type StepUpChallenge,
  type StepUpKind,
} from '../../state/stepup/stepup.js'
import type { Transport } from '../api.js'

/** Confirm asks the person to confirm one challenge and says whether they did. */
export type Confirm = (challenge: StepUpChallenge) => Promise<boolean>

/** STEP_UP_MESSAGE is the kind of the one message the returned step-up page sends the page that opened it. */
export const STEP_UP_MESSAGE = 'baori-step-up'

/** The path a step-up sign-in returns to, which tells the opener how it ended. */
export const STEP_UP_DONE = '/console/step-up/done'

const headersOf = (init: RequestInit | undefined): Record<string, string> =>
  (init?.headers as Record<string, string> | undefined) ?? {}

/** cancelled is the answer a guarded call gets when the person did not confirm: refused, nothing done, and saying so. */
const cancelled = (): Response =>
  new Response(JSON.stringify({ error: STEP_UP_WORDS.cancelled }), {
    status: 403,
    headers: { 'content-type': 'application/json' },
  })

/**
 * stepUpTransport wraps the console's transport: a guarded call answered 401 step_up_required opens the step-up for
 * its challenge, and once confirmed the very same call is sent again naming the challenge, so the action resumes
 * where the person left it. A call the person does not confirm is refused and says nothing was done. The browser only
 * ever names the challenge; the runtime holds the confirmation.
 */
export const stepUpTransport =
  (transport: Transport, confirm: Confirm): Transport =>
  async (url, init) => {
    const first = await transport(url, init)
    if (first.status !== 401) return first
    const body: unknown = await first
      .clone()
      .json()
      .catch(() => undefined)
    const challenge = readChallenge(first.status, body)
    if (challenge === undefined) return first
    if (!(await confirm(challenge))) return cancelled()
    return transport(url, { ...init, headers: { ...headersOf(init), ...retryHeaders(challenge) } })
  }

/** How a returned step-up ended, as the page it returned to reads its address. */
export interface StepUpReturn {
  readonly challenge: string
  readonly confirmed: boolean
}

/** stepUpReturn reads the returned step-up page's address: the challenge and whether the sign-in finished. */
export const stepUpReturn = (path: string, search: string): StepUpReturn | undefined => {
  if (path !== STEP_UP_DONE) return undefined
  const query = new URLSearchParams(search)
  return { challenge: query.get('challenge') ?? '', confirmed: query.get('reconfirm') === 'done' }
}

/** Where a message came from and which challenge the page is waiting on. */
export interface Awaited {
  readonly origin: string
  readonly here: string
  readonly challenge: string
}

/** readStepUpMessage reads the returned page's message, from this origin only, for the challenge asked. */
export const readStepUpMessage = (data: unknown, awaited: Awaited): boolean | undefined => {
  if (awaited.origin !== awaited.here || typeof data !== 'object' || data === null) return undefined
  const message = data as { kind?: unknown; challenge?: unknown; confirmed?: unknown }
  if (message.kind !== STEP_UP_MESSAGE || typeof message.confirmed !== 'boolean') return undefined
  if (message.confirmed && message.challenge !== awaited.challenge) return undefined
  return message.confirmed
}

const isKind = (value: unknown): value is StepUpKind =>
  typeof value === 'string' && (STEP_UP_KINDS as readonly string[]).includes(value)

/** boundAction reads the exact action a challenge restates from the runtime, or a plain one when it cannot. */
export const boundAction = async (
  challenge: StepUpChallenge,
  transport: Transport = (url, init) => fetch(url, init),
): Promise<BoundAction> => {
  const answer = await transport(`/console/step-up/challenge/${encodeURIComponent(challenge.id)}`, {
    credentials: 'same-origin',
  }).catch(() => undefined)
  const body = (await answer?.json().catch(() => undefined)) as
    { kind?: unknown; target?: unknown } | undefined
  return {
    kind: isKind(body?.kind) ? body.kind : 'production-change',
    target: typeof body?.target === 'string' ? body.target : 'this action',
  }
}
