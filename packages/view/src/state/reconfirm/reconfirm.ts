import type { ViewState } from '../view-state.js'

/** Where the console starts a fresh sign-in, as the guard names it beside a refused high-risk answer. */
export const SIGN_IN_AGAIN = '/console/sign-in/start?fresh=1'

/** The word the guard adds to the card's address when a fresh sign-in ends. */
const RETURNED = 'reconfirm'

export type Returned = 'done' | 'failed'

/**
 * Where a high-risk answer's re-confirmation stands on the card: asked after a refused answer, asked again once a
 * sign-in grew too old, waiting while the person signs in, cancelled, failed, or done and asking for the answer again.
 */
export type Phase = 'asked' | 'expired' | 'waiting' | 'cancelled' | 'failed' | 'done'

/** What the card says in each phase. No phase sends an answer; the person chooses approve or decline again. */
export const RECONFIRM_WORDS: Readonly<Record<Phase, string>> = {
  asked:
    'This is a high-risk approval, so you need to sign in again before you answer. Your answer was not sent and the approval is still open.',
  expired:
    'Your sign-in is too old for a high-risk answer, so your answer was not sent. Sign in again; the approval is still open.',
  waiting: 'Waiting for sign-in. When you are back, choose approve or decline again.',
  cancelled: 'Answer not sent. The approval is still open.',
  failed: 'Sign-in did not finish, so your answer was not sent. The approval is still open.',
  done: 'You signed in again. Choose approve or decline again: nothing you chose before was sent.',
}

/** How the fresh sign-in the page's address names ended, if it names one. */
export const returnedFrom = (search: string): Returned | undefined => {
  const word = new URLSearchParams(search).get(RETURNED)
  return word === 'done' || word === 'failed' ? word : undefined
}

/** The page's address without the word of a fresh sign-in, so a reload does not say it again. */
export const withoutReturned = (search: string): string => {
  const kept = new URLSearchParams(search)
  kept.delete(RETURNED)
  const text = kept.toString()
  return text === '' ? '' : `?${text}`
}

/** The address that signs the person in again and brings them back to this run's card. */
export const signInAddress = (signIn: string | undefined, runId: string | undefined): string => {
  const start = signIn ?? SIGN_IN_AGAIN
  const back = runId === undefined ? '/' : `/?run=${encodeURIComponent(runId)}`
  return `${start}${start.includes('?') ? '&' : '?'}return=${encodeURIComponent(back)}`
}

/** The phase a refusal asking for a fresh sign-in opens: asked, or expired when the person just signed in again. */
export const askedPhase = (returned: Returned | undefined): Phase =>
  returned === 'done' ? 'expired' : 'asked'

/** Phases that ask for a sign-in and so offer the button that starts one. */
export const offersSignIn = (phase: Phase): boolean =>
  phase === 'asked' || phase === 'expired' || phase === 'failed' || phase === 'cancelled'

/** When an answer was given, as a person reads it. */
export const answeredWhen = (ms: number): string =>
  `${new Date(ms).toISOString().slice(0, 16).replace('T', ' ')} UTC`

/** What an answer's sending says: whether one is on its way, the guard's refusal and the sign-in it asks for. */
export interface AnswerWord {
  readonly answering: boolean
  readonly refused?: string
  readonly signIn?: string
}

const FORGOTTEN: ReadonlySet<string> = new Set(['answerRefused', 'signInAsked'])

/** The view after an answer's word: the last refusal and sign-in asked are forgotten, and the new ones kept. */
export const afterAnswer = (
  state: ViewState,
  { answering, refused, signIn }: AnswerWord,
): ViewState => ({
  ...(Object.fromEntries(
    Object.entries(state).filter(([key]) => !FORGOTTEN.has(key)),
  ) as unknown as ViewState),
  answering,
  ...(refused === undefined ? {} : { answerRefused: refused }),
  ...(signIn === undefined ? {} : { signInAsked: signIn }),
})
