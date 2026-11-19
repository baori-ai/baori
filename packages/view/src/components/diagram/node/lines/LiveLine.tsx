import type { ReactElement } from 'react'
import type { Step } from '@baori/contract'

import type { StepState } from '../../../../state/run-state.js'
import { joinedText, newestWords, streamState, textHidden } from '../../../../state/stream/text.js'

export interface LiveLineProps {
  readonly step: Step
  readonly state?: StepState | undefined
}

/** The newest words of a live AI step's answer, short, on the step itself; the side panel holds the whole text. */
export const LiveLine = ({ step, state }: LiveLineProps): ReactElement | null => {
  if (step.kind !== 'ai' || state?.stream === undefined || textHidden(step.output)) return null
  const where = streamState(state)
  if (where === 'done') return null
  return (
    <span className="node-stream" data-stream={where} aria-hidden="true">
      {newestWords(joinedText(state.stream))}
    </span>
  )
}
