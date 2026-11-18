import type { ReactElement } from 'react'

import { rowWords, type Move } from '../../state/controls/controls.js'

export interface RowListProps {
  readonly move: Move
}

/** The action's row of the B7 table, one column a line, so every outcome is read before the confirm. */
export const RowList = ({ move }: RowListProps): ReactElement => (
  <ul className="control-row">
    {rowWords(move).map((words) => (
      <li key={words}>{words}</li>
    ))}
  </ul>
)
