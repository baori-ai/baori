import type { ReactElement } from 'react'

import type { BoardPhase } from '../../state/brain/board-state.js'
import { BoardFailure } from './BoardFailure.js'
import { Measures } from './Measures.js'
import { Nothing } from './Nothing.js'
import { Problems } from './Problems.js'
import { Queued } from './Queued.js'

export interface BoardViewProps {
  readonly phase: BoardPhase
  readonly onRetry: () => void
}

/** The See board: the picture by group, its problems and the queued happenings. It only reads; no control here changes the picture. */
export const BoardView = ({ phase, onRetry }: BoardViewProps): ReactElement => (
  <section aria-labelledby="brain-title" data-brain={phase.phase} className="brain-page">
    <h2 id="brain-title" className="brain-heading">
      See: the picture of the business
    </h2>
    {phase.phase === 'loading' ? (
      <p role="status" data-brain-loading="yes" className="brain-muted">
        Loading the picture.
      </p>
    ) : null}
    {phase.phase === 'error' ? <BoardFailure sentence={phase.sentence} onRetry={onRetry} /> : null}
    {phase.phase === 'ready' ? (
      phase.board.empty ? (
        <Nothing />
      ) : (
        <>
          <Measures board={phase.board} />
          <Problems board={phase.board} />
          <Queued board={phase.board} />
        </>
      )
    ) : null}
  </section>
)
