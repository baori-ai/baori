import type { ReactElement } from 'react'

import type { StepState } from '../../../state/run-state.js'
import { joinedText, STREAM_WORDS, streamState } from '../../../state/stream/text.js'

export interface StreamDetailProps {
  readonly state?: StepState | undefined
  readonly hidden?: boolean
}

/**
 * A live AI step's answer as it is written, in full and as plain text. Only a change of state is
 * announced, politely; the words themselves are not, and nothing types itself out.
 */
export const StreamDetail = ({ state, hidden = false }: StreamDetailProps): ReactElement | null => {
  const where = streamState(state, hidden)
  if (where === undefined) return null
  const text = state?.stream === undefined || hidden ? '' : joinedText(state.stream)
  return (
    <section className="stream" data-stream={where} aria-label="The answer as it is written">
      <p className="stream-state" role="status" aria-live="polite">
        {STREAM_WORDS[where]}
      </p>
      {text === '' ? null : (
        <pre className="stream-text" data-partial={where === 'cut' ? 'yes' : undefined}>
          {text}
        </pre>
      )}
    </section>
  )
}
