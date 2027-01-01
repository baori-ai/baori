import { useCallback, useEffect, useReducer } from 'react'

import type { BoardApi } from '../../data/brain/board-api.js'
import { stopHold } from '../../data/hold/stop-hold.js'
import {
  failureSentence,
  firstBoard,
  reduceBoard,
  servesNoBoard,
  type BoardPhase,
} from '../../state/brain/board-state.js'

/** How often the board reads the picture again. */
const READ_EVERY_MS = 30_000

/**
 * Reads the board now and every half minute; a failed read keeps the last picture beside its sentence, and a guard
 * with no board route leaves it absent. Mounted only on the page that shows it, so leaving the page stops the reads.
 */
export function useBoard(api: BoardApi): {
  readonly phase: BoardPhase
  readonly retry: () => void
} {
  const [phase, dispatch] = useReducer(reduceBoard, firstBoard)
  const read = useCallback(() => {
    dispatch({ type: 'asked' })
    api.board().then(
      (board) => {
        dispatch({ type: 'loaded', board })
      },
      (error: unknown) => {
        if (servesNoBoard(error)) dispatch({ type: 'absent' })
        else dispatch({ type: 'failed', sentence: failureSentence(error) })
      },
    )
  }, [api])
  useEffect(() => {
    const first = setTimeout(read)
    const every = setInterval(() => {
      if (!stopHold.held()) read()
    }, READ_EVERY_MS)
    return () => {
      clearTimeout(first)
      clearInterval(every)
    }
  }, [read])
  return { phase, retry: read }
}
