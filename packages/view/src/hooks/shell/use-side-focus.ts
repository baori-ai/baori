import { useLayoutEffect, type RefObject } from 'react'

const PLACE = '[data-presenter-button]'

/** Presenter mode takes the sidebar away, so a focus that was inside it moves to the player's presenter button. */
export function useSideFocus(side: RefObject<HTMLElement | null>): void {
  useLayoutEffect(() => {
    const held = side.current
    return () => {
      if (held?.contains(document.activeElement) !== true) return
      document.querySelector<HTMLElement>(PLACE)?.focus()
    }
  }, [side])
}
