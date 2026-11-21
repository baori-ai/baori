/**
 * The step-up prompt's words and rules, apart from any screen. A guarded action answers 401 step_up_required with a
 * challenge bound to that exact action; the prompt restates the action, offers the passkey first and a fallback,
 * keeps the pending action and the form input whatever happens, and returns the person to that same action. The
 * browser only ever carries the challenge id: the confirmation is fetched and held by the runtime.
 */

/** The closed list of guarded kinds, as the runtime names them. */
export const STEP_UP_KINDS = [
  'secret',
  'production-change',
  'deploy',
  'delete',
  'approver-change',
  'cloud-account-change',
  'subject-show',
  'subject-erase',
  'subject-correct',
  'high-risk-approval',
] as const

export type StepUpKind = (typeof STEP_UP_KINDS)[number]

/** A challenge as the runtime answers it: its id, the prompt address and its expiry. */
export interface StepUpChallenge {
  readonly id: string
  readonly url: string
  readonly expiresAt: string
}

/** The exact action a challenge is bound to, as the runtime restates it, with an amount for an approval. */
export interface BoundAction {
  readonly kind: StepUpKind
  readonly target: string
  readonly amount?: string
}

const ACTION_WORDS: Readonly<Record<StepUpKind, string>> = {
  secret: 'Change the secret',
  'production-change': 'Change production:',
  deploy: 'Deploy',
  delete: 'Delete',
  'approver-change': 'Change the approvers of',
  'cloud-account-change': 'Change the cloud account',
  'subject-show': "Show this person's data:",
  'subject-erase': "Erase this person's data:",
  'subject-correct': "Correct this person's data:",
  'high-risk-approval': 'Approve',
}

/** restate is the one sentence naming exactly what the confirmation is bound to: which secret, which approval and amount. */
export const restate = (action: BoundAction): string => {
  const amount = action.amount === undefined ? '' : ` for ${action.amount}`
  return `${ACTION_WORDS[action.kind]} ${action.target}${amount}`
}

/** The words of the prompt, the same on every screen. */
export const STEP_UP_WORDS = {
  title: 'Confirm it is you',
  bound: 'This confirmation is for this one action only:',
  passkey: 'Confirm with your passkey',
  fallback: 'Use another way to sign in',
  cancel: 'Cancel',
  cancelled: 'Not done. Nothing was changed, and what you typed is kept.',
  passkeyFailed:
    'Your passkey did not finish, so nothing was changed. Try again, or use another way to sign in.',
  passkeyMissing:
    'No passkey is available on this device, so nothing was changed. Use another way to sign in.',
  done: 'Confirmed. Finishing the action you started.',
  idleWarning: 'You will be signed out soon because you have been away. Stay signed in?',
  stay: 'Stay signed in',
} as const

/** readChallenge reads a 401 step_up_required answer, or nothing when the answer is anything else. */
export const readChallenge = (status: number, body: unknown): StepUpChallenge | undefined => {
  if (status !== 401 || !isRecord(body) || body.code !== 'step_up_required') return undefined
  return isRecord(body.challenge) ? challengeOf(body.challenge) : undefined
}

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null

const isLocal = (url: string): boolean => url.startsWith('/') && !url.startsWith('//')

/** challengeOf reads a challenge whose id is the runtime's hex and whose prompt is on the runtime's own origin. */
const challengeOf = (challenge: Record<string, unknown>): StepUpChallenge | undefined => {
  const { id, url, expiresAt } = challenge
  if (typeof id !== 'string' || typeof url !== 'string' || typeof expiresAt !== 'string')
    return undefined
  return /^[0-9a-f]{48}$/.test(id) && isLocal(url) ? { id, url, expiresAt } : undefined
}

/** The headers a retried guarded call carries: the challenge id only, never a confirmation. */
export const retryHeaders = (challenge: StepUpChallenge): Readonly<Record<string, string>> => ({
  'Baori-Step-Up': challenge.id,
})

/** Where the person confirms with the runtime's sign-in, bound to the challenge, and comes back to the same place. */
export const confirmAddress = (challenge: StepUpChallenge, back: string): string =>
  `/console/sign-in/start?challenge=${encodeURIComponent(challenge.id)}&return=${encodeURIComponent(back)}`

/** How a step-up ended for the action that asked for it. */
export type StepUpOutcome = 'confirmed' | 'cancelled' | 'failed'

/** The status a refused retry answers with, in words the page shows. */
export const refusedWords = (code: string): string =>
  code === 'challenge_expired'
    ? 'The confirmation took too long, so nothing was changed. Start the action again.'
    : 'That confirmation was for a different action, so nothing was changed.'

/** How long before the idle sign-out the warning appears: two minutes, so a person has time to choose. */
export const WARN_BEFORE_MS = 2 * 60 * 1000

/** warnAt is when the idle warning appears for a session idle at idleAt, never before now. */
export const warnAt = (idleAt: number, now: number, lead: number = WARN_BEFORE_MS): number =>
  Math.max(now, idleAt - lead)
