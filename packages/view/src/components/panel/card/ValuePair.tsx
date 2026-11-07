import type { ReactElement } from 'react'

import { fieldText } from '../../../state/answer.js'
import type { ApprovalState } from '../../../state/run-state.js'

export interface ValuePairProps {
  readonly approval: ApprovalState
}

export const ValuePair = ({ approval }: ValuePairProps): ReactElement => {
  const approved = approval.approved ?? {}
  return (
    <div className="pair" data-pair="values">
      <span className="pair-head">field</span>
      <span className="pair-head">proposed</span>
      <span className="pair-head">approved</span>
      {Object.keys(approval.proposed).flatMap((field) => [
        <span key={`${field}-name`}>{field}</span>,
        <span key={`${field}-proposed`} className="pair-value" data-proposed={field}>
          {fieldText(approval.proposed[field])}
        </span>,
        <span
          key={`${field}-approved`}
          className={`pair-value ${approved[field] === approval.proposed[field] ? '' : 'pair-changed'}`}
          data-approved={field}
        >
          {fieldText(approved[field])}
        </span>,
      ])}
    </div>
  )
}
