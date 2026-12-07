import type { ReactElement } from 'react'

import type { Board } from '../../../data/brain/board-api.js'
import { problemRows, stuckLeftOut } from '../../../state/brain/board-state.js'
import { ToneLabel } from '../../brain/ToneLabel.js'

/** The stuck things and the happenings no agent handles, each with its label, or one line when there are none. */
export const StuckRows = ({ board }: { readonly board: Board }): ReactElement => {
  const rows = problemRows(board)
  const left = stuckLeftOut(board)
  if (rows.length === 0)
    return (
      <p className="quiet-line" data-stuck-rows="none">
        Nothing is stuck, and every happening has an agent.
      </p>
    )
  return (
    <ul className="stuck-rows">
      {rows.map((row) => (
        <li key={row.key} data-problem={row.label}>
          <ToneLabel tone={row.tone} text={row.label} />
          <span className="brain-kind">{row.kind}</span>
          <span>{row.detail}</span>
        </li>
      ))}
      {left === 0 ? null : (
        <li className="quiet-line">{`${String(left)} more stuck things are not listed.`}</li>
      )}
    </ul>
  )
}
