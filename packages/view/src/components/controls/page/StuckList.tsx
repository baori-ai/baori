import { useId, type ReactElement } from 'react'

import { guardBoardApi } from '../../../data/brain/board-api.js'
import { BoardFailure } from '../../brain/BoardFailure.js'
import { useBoard } from '../../brain/use-board.js'
import { StuckRows } from './StuckRows.js'

const board = guardBoardApi()

/**
 * Stuck or unhandled, from the Brain board the guard serves: left out when it serves none, a plain error with Try
 * again when the read fails, never sample data. Its reads stop when the page is left.
 */
export const StuckList = (): ReactElement | null => {
  const { phase, retry } = useBoard(board)
  const titleId = useId()
  if (phase.phase === 'absent') return null
  return (
    <section className="page-box" aria-labelledby={titleId} data-stuck={phase.phase}>
      <h2 id={titleId}>Stuck or unhandled</h2>
      <p className="quiet-line">Things that will not move without someone.</p>
      {phase.phase === 'loading' ? (
        <p className="quiet-line" role="status">
          Loading what is stuck.
        </p>
      ) : null}
      {phase.phase === 'error' ? <BoardFailure sentence={phase.sentence} onRetry={retry} /> : null}
      {phase.phase === 'ready' ? <StuckRows board={phase.board} /> : null}
    </section>
  )
}
