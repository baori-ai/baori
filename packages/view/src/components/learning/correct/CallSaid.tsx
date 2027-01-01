import type { ReactElement } from 'react'

import type { Call } from '../../../hooks/learning/use-correct.js'

export interface CallSaidProps {
  readonly call: Call
}

/** What a call said last: a refusal is spoken at once, a success politely. */
export const CallSaid = ({ call }: CallSaidProps): ReactElement => (
  <>
    <p role="status" aria-live="polite">
      {call.said}
    </p>
    {call.problem === undefined ? null : (
      <p className="said" role="alert">
        {call.problem}
      </p>
    )}
  </>
)
