import type { ReactElement } from 'react'

import type { Squares } from '../../hooks/runs/use-run-history.js'

export interface StepSquaresProps {
  readonly squares: Squares
}

/** The run's steps as small squares, each named for a screen reader; or why they are not shown. */
export const StepSquares = ({ squares }: StepSquaresProps): ReactElement => {
  if (squares === 'loading') return <p className="quiet-line">Loading the steps.</p>
  if (squares === 'live') return <p className="quiet-line">The steps show once the run ends.</p>
  if (squares === 'failed')
    return (
      <p className="page-error" role="alert">
        The steps of this run could not be read.
      </p>
    )
  return (
    <>
      <ol className="step-squares" aria-label="Steps">
        {squares.map((square) => (
          <li
            key={square.path}
            data-square={square.state}
            aria-label={`Step ${String(square.number)}, ${square.title}: ${square.state}`}
            title={`${String(square.number)}. ${square.title}`}
          />
        ))}
      </ol>
      <p className="step-legend">
        Filled: done · dashed: not needed · amber: waiting · red: failed
      </p>
    </>
  )
}
