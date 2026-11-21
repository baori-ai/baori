import {
  boundAction,
  STEP_UP_DONE,
  STEP_UP_MESSAGE,
  readStepUpMessage,
  stepUpReturn,
} from '../../data/stepup/step-up.js'
import { confirmAddress, type StepUpChallenge } from '../../state/stepup/stepup.js'
import { openStepUp, type PasskeyResult } from './stepup-prompt.js'

const POPUP = 'popup,width=480,height=680'
const CLOSED_POLL_MS = 500

/** signInWindow opens the runtime's own sign-in bound to the challenge in a new window, and waits for how it ended. */
const signInWindow = (challenge: StepUpChallenge): Promise<PasskeyResult> => {
  const opened = window.open(confirmAddress(challenge, STEP_UP_DONE), 'baori-step-up', POPUP)
  if (opened === null) return Promise.resolve('unavailable')
  return new Promise<PasskeyResult>((resolve) => {
    const finish = (result: PasskeyResult): void => {
      window.removeEventListener('message', listen)
      clearInterval(watch)
      resolve(result)
    }
    const listen = (event: MessageEvent): void => {
      if (event.source !== opened) return
      const confirmed = readStepUpMessage(event.data, {
        origin: event.origin,
        here: location.origin,
        challenge: challenge.id,
      })
      if (confirmed !== undefined) finish(confirmed ? 'ok' : 'cancelled')
    }
    const watch = setInterval(() => {
      if (opened.closed) finish('cancelled')
    }, CLOSED_POLL_MS)
    window.addEventListener('message', listen)
  })
}

/**
 * confirmInBrowser is the console's step-up: the prompt restating the exact action, the passkey first through the
 * runtime's own sign-in in a new window, and a fallback that signs in on this page and comes back to it.
 */
export const confirmInBrowser = async (challenge: StepUpChallenge): Promise<boolean> => {
  const opener =
    document.activeElement instanceof HTMLElement ? document.activeElement : document.body
  const outcome = await openStepUp({
    doc: document,
    action: await boundAction(challenge),
    challenge,
    opener,
    passkey: () => signInWindow(challenge),
    fallback: () => {
      location.assign(confirmAddress(challenge, location.pathname + location.search))
    },
  })
  return outcome === 'confirmed'
}

/**
 * announceStepUp runs on the page a step-up sign-in returns to: it tells the console page that opened it how the
 * step-up ended, by the challenge id alone and to this origin only, and closes. It says whether this was that page.
 */
export const announceStepUp = (): boolean => {
  const returned = stepUpReturn(location.pathname, location.search)
  if (returned === undefined) return false
  const opener = window.opener as Window | null
  opener?.postMessage({ kind: STEP_UP_MESSAGE, ...returned }, location.origin)
  window.close()
  return true
}
