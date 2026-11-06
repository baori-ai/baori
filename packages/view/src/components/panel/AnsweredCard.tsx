import type { ReactElement } from 'react'

import type { ApprovalState } from '../../state/run-state.js'
import { Fact } from './Fact.js'
import { ValuePair } from './ValuePair.js'

export interface AnsweredCardProps {
  readonly approval: ApprovalState
  readonly condition?: string
}

const WORDS: Readonly<Partial<Record<ApprovalState['status'], string>>> = {
  approved: 'Approved',
  declined: 'Declined',
  expired: 'Past its deadline',
  skipped: 'Skipped',
  refused: 'Refused',
  pending: 'Waiting for an answer',
}

export const AnsweredCard = ({ approval, condition }: AnsweredCardProps): ReactElement => (
  <section className="card" data-card="answered" aria-label="Approval">
    <h2 className={`card-title ${approval.status === 'approved' ? 'card-title-done' : ''}`}>
      {WORDS[approval.status]}
    </h2>
    {condition === undefined ? null : <p className="card-condition">{condition}</p>}
    {approval.sentence === undefined ? null : <p className="said">{approval.sentence}</p>}
    {approval.approved === undefined ? null : <ValuePair approval={approval} />}
    {approval.by === undefined ? null : (
      <Fact label="Named in the answer, not verified" value={approval.by} />
    )}
    {approval.comment === undefined ? null : <Fact label="Comment" value={approval.comment} />}
  </section>
)
