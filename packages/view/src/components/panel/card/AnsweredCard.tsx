import type { ReactElement } from 'react'

import { answeredWhen } from '../../../state/reconfirm/reconfirm.js'
import type { ApprovalState } from '../../../state/run-state.js'
import { CardButtons } from './CardButtons.js'
import { Fact } from '../detail/Fact.js'
import { ValuePair } from './ValuePair.js'

export interface AnsweredCardProps {
  readonly approval: ApprovalState
  readonly condition?: string | undefined
  readonly stoppedAnswers?: boolean | undefined
  readonly runEnded?: string | undefined
}

const WORDS: Readonly<Partial<Record<ApprovalState['status'], string>>> = {
  approved: 'Approved',
  declined: 'Declined',
  expired: 'Past its deadline',
  skipped: 'Skipped',
  refused: 'Refused',
  pending: 'Waiting for an answer',
}

const noop = (): void => undefined

/** Who answered: the signed-in person and when, or the name typed in the answer, not verified. */
const AnsweredBy = ({ approval }: { readonly approval: ApprovalState }): ReactElement | null => {
  const { by, person, answeredAt } = approval
  if (person === undefined)
    return by === undefined ? null : <Fact label="Named in the answer, not verified" value={by} />
  return (
    <>
      <Fact label="Answered by, signed in" value={`${by ?? ''} (${person})`} />
      {answeredAt === undefined ? null : (
        <Fact label="Answered at" value={answeredWhen(answeredAt)} />
      )}
    </>
  )
}

/** An approval that let the run go on to finish reads as done. */
const isDone = (approval: ApprovalState, runEnded: string | undefined): boolean =>
  approval.status === 'approved' && runEnded === undefined

export const AnsweredCard = ({
  approval,
  condition,
  stoppedAnswers,
  runEnded,
}: AnsweredCardProps): ReactElement => (
  <section className="card" data-card="answered" aria-label="Approval">
    <h2
      className={isDone(approval, runEnded) ? 'card-title card-title-done' : 'card-title'}
      data-done={isDone(approval, runEnded) ? 'yes' : undefined}
    >
      {WORDS[approval.status]}
    </h2>
    {condition === undefined ? null : <p className="card-condition">{condition}</p>}
    {approval.sentence === undefined ? null : <p className="said">{approval.sentence}</p>}
    {runEnded === undefined ? null : (
      <p className="said" data-run-ended="yes">
        {`The run did not finish after this answer: ${runEnded}`}
      </p>
    )}
    {approval.approved === undefined ? null : <ValuePair approval={approval} />}
    <AnsweredBy approval={approval} />
    {approval.comment === undefined ? null : <Fact label="Comment" value={approval.comment} />}
    {stoppedAnswers === true ? <CardButtons closed onApprove={noop} onDecline={noop} /> : null}
  </section>
)
