import type { ReactElement } from 'react'

export interface BoardFailureProps {
  readonly sentence: string
  readonly onRetry: () => void
}

/** The board could not be read: the reason and a way to try again. */
export const BoardFailure = ({ sentence, onRetry }: BoardFailureProps): ReactElement => (
  <p role="alert" data-brain="error" className="brain-card">
    <span className="brain-kind">The board could not be read.</span>
    <span>{sentence}</span>
    <button type="button" onClick={onRetry}>
      Try again
    </button>
  </p>
)
