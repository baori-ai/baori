import { STEP_UP_WORDS } from '../../state/stepup/stepup.js'
import { button, text } from './stepup-prompt.js'

/** What the idle warning is shown with: the page, when the session goes idle, the clock and the stay choice. */
export interface IdleOptions {
  readonly doc: Document
  readonly warnInMs: number
  readonly onStay: () => void
  readonly schedule?: (run: () => void, ms: number) => void
}

/**
 * watchIdle shows a warning with a stay-signed-in choice before the idle sign-out, as an alert dialog that takes
 * focus, so a person using a keyboard or a screen reader has the time WCAG 2.2.1 asks for.
 */
export const watchIdle = (options: IdleOptions): void => {
  const { doc } = options
  const schedule = options.schedule ?? ((run, ms) => setTimeout(run, ms))
  schedule(() => {
    const opener = doc.activeElement instanceof HTMLElement ? doc.activeElement : doc.body
    const warning = doc.createElement('div')
    warning.setAttribute('role', 'alertdialog')
    warning.setAttribute('aria-modal', 'true')
    warning.setAttribute('aria-labelledby', 'idle-warning')
    warning.dataset.idleWarning = ''
    const words = text(doc, 'p', STEP_UP_WORDS.idleWarning)
    words.id = 'idle-warning'
    const stay = button(doc, STEP_UP_WORDS.stay, 'stay')
    warning.append(words, stay)
    doc.body.append(warning)
    stay.focus()
    stay.addEventListener('click', () => {
      warning.remove()
      opener.focus()
      options.onStay()
    })
  }, options.warnInMs)
}
