import type { ReactElement } from 'react'

import { Icon } from '../player/Icon.js'

/** The same step rule in plain words or with its technical names, so the person sees what Words changes. */
export const WordsSample = ({ technical }: { readonly technical: boolean }): ReactElement => (
  <div className="write" data-words-sample={technical ? 'technical' : 'plain'}>
    <span className="write-mark">
      <Icon name={technical ? 'code' : 'plain'} className="write-icon" />
    </span>
    <div>
      <b>
        {technical ? 'idempotency: stripe.refund, unique(order.id)' : 'Guarded: sent at most once'}
      </b>
      <small>
        {technical
          ? 'How the same rule reads with technical names'
          : 'How a step rule reads in plain words'}
      </small>
    </div>
  </div>
)
