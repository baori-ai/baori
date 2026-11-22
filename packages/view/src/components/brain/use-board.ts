import { useCallback, useEffect, useReducer } from 'react'

import type { BoardApi } from '../../data/brain/board-api.js'
import {
  failureSentence,
  firstBoard,
  reduceBoard,
  type BoardPhase,
} from '../../state/brain/board-state.js'

/** How often the board reads the picture again. */
const READ_EVERY_MS = 30_000

/** Reads the board now and every half minute; a failed read keeps the last picture beside its sentence. */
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
        dispatch({ type: 'failed', sentence: failureSentence(error) })
      },
    )
  }, [api])
  useEffect(() => {
    const first = setTimeout(read)
    const every = setInterval(read, READ_EVERY_MS)
    return () => {
      clearTimeout(first)
      clearInterval(every)
    }
  }, [read])
  return { phase, retry: read }
}
