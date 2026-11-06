import { useEffect, useRef, type Dispatch } from 'react'

import type { ViewAction } from '../state/reduce-view.js'

const CONTROLS = 'button, input, textarea, select, a, summary, [contenteditable]'

const onAControl = (target: EventTarget | null): boolean =>
  target instanceof Element && target.closest(CONTROLS) !== null

const focusStep = (path: string): void => {
  const found = document.querySelector<HTMLElement>(`[data-step="${CSS.escape(path)}"]`)
  found?.focus()
}

/** Space plays only with focus on no control, and escape closes the panel and returns to its node. */
export function useKeys(
  panel: string | undefined,
  play: () => void,
  dispatch: Dispatch<ViewAction>,
): void {
  const held = useRef({ panel, play })
  held.current = { panel, play }
  useEffect(() => {
    const onKey = (event: KeyboardEvent): void => {
      if (event.code === 'Space' && !onAControl(event.target)) {
        event.preventDefault()
        held.current.play()
      }
      if (event.key === 'Escape' && held.current.panel !== undefined) {
        const path = held.current.panel
        dispatch({ type: 'panel' })
        focusStep(path)
      }
    }
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('keydown', onKey)
    }
  }, [dispatch])
}
