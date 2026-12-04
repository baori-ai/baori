import { useEffect, useEffectEvent, type Dispatch } from 'react'

import type { ViewAction } from '../state/reduce-view.js'
import { viewAway } from './shell/view-away.js'

const CONTROLS = 'button, input, textarea, select, a, summary, [contenteditable]'

const RUN_ROW = '[data-run]'

export interface SpaceKeys {
  /** Space with focus on no control. */
  readonly play: () => void
  /** Pauses or plays the story; false when no story is open or it has ended. */
  readonly toggle: () => boolean
  /** Leaves presenter mode; false when it was not on. */
  readonly leave: () => boolean
}

interface Held {
  readonly panel: string | undefined
  readonly keys: SpaceKeys
}

const within = (target: EventTarget | null, selector: string): boolean =>
  target instanceof Element && target.closest(selector) !== null

const focusStep = (path: string): void => {
  const found = document.querySelector<HTMLElement>(`[data-step="${CSS.escape(path)}"]`)
  found?.focus()
}

/** Space on a run row belongs to the story while one plays, so the row is not pressed. */
const onRunRow = (event: KeyboardEvent, keys: SpaceKeys): boolean => {
  if (!within(event.target, RUN_ROW)) return false
  if (!event.repeat && !keys.toggle()) return false
  event.preventDefault()
  return true
}

const onSpace = (event: KeyboardEvent, keys: SpaceKeys): boolean => {
  if (onRunRow(event, keys)) return true
  if (within(event.target, CONTROLS)) return false
  event.preventDefault()
  keys.play()
  return false
}

const onEscape = (held: Held, dispatch: Dispatch<ViewAction>): void => {
  if (held.keys.leave() || held.panel === undefined) return
  const path = held.panel
  dispatch({ type: 'panel' })
  focusStep(path)
}

/** Space plays, or pauses a story; escape leaves presenter mode, else closes the panel. */
export function useKeys(
  panel: string | undefined,
  keys: SpaceKeys,
  dispatch: Dispatch<ViewAction>,
): void {
  const space = useEffectEvent((event: KeyboardEvent): boolean => onSpace(event, keys))
  const escape = useEffectEvent((): void => {
    onEscape({ panel, keys }, dispatch)
  })
  useEffect(() => {
    let taken = false
    const onKey = (event: KeyboardEvent): void => {
      if (viewAway()) return
      if (event.code === 'Space') taken = space(event)
      if (event.key === 'Escape') escape()
    }
    const onKeyUp = (event: KeyboardEvent): void => {
      if (event.code !== 'Space' || !taken) return
      taken = false
      event.preventDefault()
    }
    document.addEventListener('keydown', onKey)
    document.addEventListener('keyup', onKeyUp)
    return () => {
      document.removeEventListener('keydown', onKey)
      document.removeEventListener('keyup', onKeyUp)
    }
  }, [])
}
