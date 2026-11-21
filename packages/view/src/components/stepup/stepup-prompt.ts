import {
  restate,
  STEP_UP_WORDS,
  type BoundAction,
  type StepUpChallenge,
  type StepUpOutcome,
} from '../../state/stepup/stepup.js'

/** What a passkey attempt came to: done, cancelled by the person, or no passkey on this device. */
export type PasskeyResult = 'ok' | 'cancelled' | 'unavailable'

/** What the prompt is opened with: the page, the exact action and its challenge, the control that opened it, and the
 * two ways to confirm, the passkey first. */
export interface PromptOptions {
  readonly doc: Document
  readonly action: BoundAction
  readonly challenge: StepUpChallenge
  readonly opener: HTMLElement
  readonly passkey: () => Promise<PasskeyResult>
  readonly fallback: () => void
}

export const button = (doc: Document, label: string, name: string): HTMLButtonElement => {
  const made = doc.createElement('button')
  made.type = 'button'
  made.textContent = label
  made.dataset.stepUp = name
  return made
}

export const text = (doc: Document, tag: string, words: string): HTMLElement => {
  const made = doc.createElement(tag)
  made.textContent = words
  return made
}

/** trapFocus keeps Tab and Shift+Tab inside the dialog, so the page behind it is never reached by keyboard. */
const trapFocus = (
  dialog: HTMLElement,
  controls: readonly HTMLButtonElement[],
  cancel: () => void,
): void => {
  dialog.addEventListener('keydown', (event) => {
    if (event.key === 'Escape') {
      event.preventDefault()
      cancel()
      return
    }
    if (event.key !== 'Tab') return
    const live = controls.filter((control) => !control.disabled)
    const first = live[0]
    const last = live.at(-1)
    const active = dialog.ownerDocument.activeElement
    if (event.shiftKey && active === first) {
      event.preventDefault()
      last?.focus()
    } else if (!event.shiftKey && active === last) {
      event.preventDefault()
      first?.focus()
    }
  })
}

interface Parts {
  readonly dialog: HTMLElement
  readonly status: HTMLElement
  readonly passkey: HTMLButtonElement
  readonly fallback: HTMLButtonElement
  readonly cancel: HTMLButtonElement
}

/** drawPrompt draws the modal dialog restating the exact action, with the passkey control first. */
const drawPrompt = (options: PromptOptions): Parts => {
  const { doc } = options
  const dialog = doc.createElement('div')
  dialog.setAttribute('role', 'dialog')
  dialog.setAttribute('aria-modal', 'true')
  dialog.setAttribute('aria-labelledby', 'step-up-title')
  dialog.dataset.stepUpPrompt = options.challenge.id
  const title = text(doc, 'h2', STEP_UP_WORDS.title)
  title.id = 'step-up-title'
  const bound = text(doc, 'strong', restate(options.action))
  bound.dataset.stepUpAction = ''
  const status = text(doc, 'p', '')
  status.setAttribute('role', 'status')
  status.setAttribute('aria-live', 'polite')
  const passkey = button(doc, STEP_UP_WORDS.passkey, 'passkey')
  const fallback = button(doc, STEP_UP_WORDS.fallback, 'fallback')
  const cancel = button(doc, STEP_UP_WORDS.cancel, 'cancel')
  const row = doc.createElement('div')
  row.append(passkey, fallback, cancel)
  dialog.append(title, text(doc, 'p', STEP_UP_WORDS.bound), bound, status, row)
  return { dialog, status, passkey, fallback, cancel }
}

/** tryPasskey runs the passkey; on a cancelled or missing passkey it says so and moves focus to the fallback. */
const tryPasskey = (
  options: PromptOptions,
  parts: Parts,
  close: (o: StepUpOutcome) => void,
): void => {
  const { passkey, status, fallback } = parts
  passkey.disabled = true
  void options.passkey().then((result) => {
    passkey.disabled = false
    if (result === 'ok') {
      close('confirmed')
      return
    }
    status.textContent =
      result === 'unavailable' ? STEP_UP_WORDS.passkeyMissing : STEP_UP_WORDS.passkeyFailed
    status.setAttribute('role', 'alert')
    fallback.focus()
  })
}

/**
 * openStepUp shows the step-up prompt as a modal dialog restating the exact action, moves focus into it on the
 * passkey control, and gives how it ended: confirmed by passkey, sent to the fallback sign-in, or cancelled. Focus
 * goes back to the control that opened it, and nothing on the page behind it is touched, so form input is kept.
 */
export const openStepUp = (options: PromptOptions): Promise<StepUpOutcome> => {
  const parts = drawPrompt(options)
  options.doc.body.append(parts.dialog)
  parts.passkey.focus()
  return new Promise<StepUpOutcome>((resolve) => {
    const close = (outcome: StepUpOutcome): void => {
      parts.dialog.remove()
      options.opener.focus()
      resolve(outcome)
    }
    trapFocus(parts.dialog, [parts.passkey, parts.fallback, parts.cancel], () => {
      close('cancelled')
    })
    parts.cancel.addEventListener('click', () => {
      close('cancelled')
    })
    parts.fallback.addEventListener('click', () => {
      options.fallback()
      close('failed')
    })
    parts.passkey.addEventListener('click', () => {
      tryPasskey(options, parts, close)
    })
  })
}
