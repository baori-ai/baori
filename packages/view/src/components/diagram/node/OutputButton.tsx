import type { ReactElement } from 'react'

import { OUTPUT } from '../../../diagram/plan-graph.js'

export interface OutputButtonProps {
  readonly done: boolean
  readonly onOpen: (path: string) => void
}

export const OutputButton = ({ done, onOpen }: OutputButtonProps): ReactElement => (
  <button
    type="button"
    className={`end end-output ${done ? 'is-done' : ''}`}
    data-step={OUTPUT}
    onClick={() => {
      onOpen(OUTPUT)
    }}
  >
    <span className="end-word">{done ? 'done' : 'not yet'}</span>
    <span className="end-label">output</span>
  </button>
)
