import type { ReactElement } from 'react'

import { QuietEmpty } from '../rail/QuietEmpty.js'

export interface BoardFailureProps {
  readonly sentence: string
  readonly onRetry: () => void
}

/** The board could not be read: said quietly, with the reason and a way to try again. */
export const BoardFailure = ({ sentence, onRetry }: BoardFailureProps): ReactElement => (
  <div data-brain="error" className="brain-card">
    <QuietEmpty where="board" sentence={`The board could not be read. ${sentence}`}>
      <button type="button" className="fresh" onClick={onRetry}>
        Try again
      </button>
    </QuietEmpty>
  </div>
)
