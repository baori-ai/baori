import { watchIdle } from '../../src/components/stepup/idle-warning.js'
import { announceStepUp, confirmInBrowser } from '../../src/components/stepup/step-up-confirm.js'
import { stepUpTransport } from '../../src/data/stepup/step-up.js'
import { openStepUp, type PasskeyResult } from '../../src/components/stepup/stepup-prompt.js'
import {
  FULL_PAGE_WORDS,
  fullPageAddress,
  paneNeedsFullPage,
  readMessage,
} from '../../src/state/pane/bridge.js'
import {
  confirmAddress,
  readChallenge,
  refusedWords,
  retryHeaders,
  STEP_UP_WORDS,
  type BoundAction,
} from '../../src/state/stepup/stepup.js'

/** What the page keeps for the test to read: the passkey answer to play, the retries sent and the sign-ins left for. */
const kept = window as unknown as {
  passkeyResult: PasskeyResult
  retried: Record<string, string>[]
  left: string[]
}

const say = (words: string): void => {
  const status = document.querySelector<HTMLElement>('[data-page-status]')
  if (status !== null) status.textContent = words
}

const send = async (body: string, headers: Record<string, string>): Promise<Response> =>
  fetch('/api/secrets/STRIPE_KEY', {
    method: 'POST',
    body,
    headers: { 'Content-Type': 'application/json', ...headers },
  })

/** The guarded action page: saving a secret asks for a step-up and, once confirmed, saves that same value. */
const guardedPage = (action: BoundAction): void => {
  const save = document.querySelector<HTMLButtonElement>('[data-save]')
  const field = document.querySelector<HTMLInputElement>('[data-secret]')
  if (save === null || field === null) return
  save.addEventListener('click', () => {
    const body = JSON.stringify({ value: field.value })
    void send(body, {}).then(async (first) => {
      const challenge = readChallenge(first.status, await first.json())
      if (challenge === undefined) return
      const outcome = await openStepUp({
        doc: document,
        action,
        challenge,
        opener: save,
        passkey: () => Promise.resolve(kept.passkeyResult),
        fallback: () => kept.left.push(confirmAddress(challenge, location.pathname)),
      })
      if (outcome !== 'confirmed') {
        say(STEP_UP_WORDS.cancelled)
        return
      }
      const headers = retryHeaders(challenge)
      kept.retried.push({ ...headers, body })
      const again = await send(body, headers)
      say(again.ok ? 'Saved STRIPE_KEY.' : refusedWords('confirmation_mismatch'))
    })
  })
}

/** The pane: when sign-in cannot finish in the frame it offers the full page, which returns to the same route. */
const pane = (route: string): void => {
  const offer = document.querySelector<HTMLElement>('[data-pane-offer]')
  if (offer === null) return
  const cookies = navigator.cookieEnabled && document.cookie.includes('pane_probe=1')
  const passkeys = typeof window.PublicKeyCredential === 'function'
  if (!paneNeedsFullPage({ cookies, passkeys })) {
    offer.textContent = 'signed-in-in-pane'
    return
  }
  const link = document.createElement('a')
  link.href = fullPageAddress(route)
  link.target = '_blank'
  link.rel = 'noopener'
  link.textContent = FULL_PAGE_WORDS.open
  offer.append(FULL_PAGE_WORDS.offer, ' ', link)
}

/** The console as wired: the guarded call goes through the step-up transport with the browser's own confirm. */
const wiredPage = (): void => {
  const save = document.querySelector<HTMLButtonElement>('[data-save]')
  const field = document.querySelector<HTMLInputElement>('[data-secret]')
  if (save === null || field === null) return
  const transport = stepUpTransport((url, init) => fetch(url, init), confirmInBrowser)
  save.addEventListener('click', () => {
    void transport('/api/secrets/STRIPE_KEY', {
      method: 'POST',
      body: JSON.stringify({ value: field.value }),
      headers: { 'Content-Type': 'application/json' },
    }).then(async (answer) => {
      say(answer.ok ? 'Saved STRIPE_KEY.' : ((await answer.json()) as { error: string }).error)
    })
  })
}

announceStepUp()

Object.assign(window, {
  e4: { guardedPage, wiredPage, pane, watchIdle, readMessage, STEP_UP_WORDS },
  retried: [],
  left: [],
  passkeyResult: 'ok',
})
