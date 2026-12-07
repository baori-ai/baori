import type { KeyboardEvent } from 'react'

const FOCUSABLE = 'button:not([disabled]), textarea, input, select, [tabindex="0"]'

/** Keeps Tab and Shift Tab inside a dialog: past its last control focus wraps to the first, and back. */
export const keepTab = (event: KeyboardEvent<HTMLElement>): void => {
  if (event.key !== 'Tab') return
  const inside = [...event.currentTarget.querySelectorAll<HTMLElement>(FOCUSABLE)]
  const first = inside[0]
  const last = inside.at(-1)
  const active = document.activeElement
  if (event.shiftKey && active === first) {
    event.preventDefault()
    last?.focus()
  } else if (!event.shiftKey && active === last) {
    event.preventDefault()
    first?.focus()
  }
}
