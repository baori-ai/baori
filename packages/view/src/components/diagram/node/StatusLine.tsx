import type { ReactElement } from 'react'

import { statusWord, type StatusWord } from '../../../diagram/words.js'

export interface StatusLineProps {
  readonly status: StatusWord
}

export const StatusLine = ({ status }: StatusLineProps): ReactElement => (
  <span className="node-status">
    <span className="node-dot" aria-hidden="true" />
    {statusWord(status)}
  </span>
)
