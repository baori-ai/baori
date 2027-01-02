import { useEffect, useRef } from 'react'

import { replayOffered } from '../../state/replay.js'
import type { AppModel } from '../use-app.js'
import { focusTitle } from './use-page-moves.js'

export interface ReplayOffer {
  /** Whether the run on screen can be replayed now. */
  readonly offered: boolean
  readonly open: () => void
}

/**
 * Opens the run on screen as a replay, by the run that ended here and not by its row, which the list may hold back.
 * Focus then goes to the page's title, as the button that was pressed is gone; a refused call leaves it on the button.
 */
export function useReplay({ state, actions, dispatch }: AppModel): ReplayOffer {
  const pressed = useRef(false)
  const { runId, run, replay, notice } = state
  useEffect(() => {
    if (!pressed.current || (!replay && notice === undefined)) return
    pressed.current = false
    if (replay) focusTitle('living-view')
  }, [replay, notice])
  const open = (): void => {
    if (runId === undefined) return
    pressed.current = true
    dispatch({ type: 'notice' })
    void actions.select({ id: runId, state: run.status, pendingApprovals: 0 })
  }
  return { offered: replayOffered(state), open }
}
