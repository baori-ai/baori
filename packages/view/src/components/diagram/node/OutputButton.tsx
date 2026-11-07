import type { ReactElement } from 'react'

import { OUTPUT } from '../../../diagram/plan-graph.js'

export interface OutputButtonProps {
  readonly done: boolean
  readonly onOpen: (path: string) => void
  readonly plain?: boolean
}

const wordOf = (done: boolean, plain: boolean): string => {
  if (plain) return 'Result'
  return done ? 'done' : 'not yet'
}

export const OutputButton = ({ done, onOpen, plain = false }: OutputButtonProps): ReactElement => (
  <button
    type="button"
    className={`end end-output ${done ? 'is-done' : ''}`}
    data-step={OUTPUT}
    onClick={() => {
      onOpen(OUTPUT)
    }}
  >
    <span className="end-word">{wordOf(done, plain)}</span>
    <span className="end-label">{plain ? 'What changed' : 'output'}</span>
  </button>
)
