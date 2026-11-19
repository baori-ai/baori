import type { ReactElement } from 'react'

import { modeWords } from '../../../../state/stream/model-mode.js'
import type { StepState } from '../../../../state/run-state.js'

export interface ModeLineProps {
  readonly state?: StepState | undefined
}

/** What a waiting AI step waits for, in plain words, on the step itself. */
export const ModeLine = ({ state }: ModeLineProps): ReactElement | null => {
  const words = modeWords(state)
  return words === undefined ? null : <span className="node-mode">{words}</span>
}
