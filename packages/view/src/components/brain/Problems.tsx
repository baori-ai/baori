import type { ReactElement } from 'react'

import type { Board } from '../../data/brain/board-api.js'
import { problemRows, stuckLeftOut } from '../../state/brain/board-state.js'
import { ToneLabel } from './ToneLabel.js'

/** The problems: stuck things, unhandled happenings and join flags, each with its label. */
export const Problems = ({ board }: { readonly board: Board }): ReactElement => {
  const rows = problemRows(board)
  const left = stuckLeftOut(board)
  return (
    <section aria-labelledby="brain-problems" data-part="problems" className="brain-section">
      <h2 id="brain-problems" className="brain-subheading">
        Problems
      </h2>
      {rows.length === 0 ? (
        <p data-problems="none" className="brain-muted">
          No problems: nothing is stuck and every happening has an agent.
        </p>
      ) : (
        <ul className="brain-list">
          {rows.map((row) => (
            <li key={row.key} data-problem={row.label} className="brain-row">
              <ToneLabel tone={row.tone} text={row.label} />
              <span className="brain-kind">{row.kind}</span>
              <span>{row.detail}</span>
            </li>
          ))}
        </ul>
      )}
      {left === 0 ? null : (
        <p data-more="stuck" className="brain-muted">
          {left} more stuck things are not listed.
        </p>
      )}
    </section>
  )
}
