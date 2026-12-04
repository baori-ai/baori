import { useRef, type ReactElement } from 'react'

import type { Clock } from '../../../data/clock.js'
import type { BoundWrite } from '../../../diagram/plan-steps.js'
import type { Answering } from '../../../hooks/use-actions.js'
import { useAnswerForm } from '../../../hooks/use-answer-form.js'
import type { PendingRow } from '../../../state/run-rows.js'
import { otherShows } from '../../../state/answer.js'
import type { ApprovalState } from '../../../state/run-state.js'
import { AnswererField } from '../AnswererField.js'
import { CardSaid } from '../CardSaid.js'
import { AddresseeRows } from './AddresseeRows.js'
import { BoundWritePart } from './BoundWritePart.js'
import { CardButtons } from './CardButtons.js'
import { CardHead } from './CardHead.js'
import { CardValues } from './CardValues.js'
import { CommentField } from './CommentField.js'
import { ChangeField } from './ChangeField.js'
import { Countdown } from './Countdown.js'

export interface ApprovalCardProps {
  readonly approval: ApprovalState
  readonly pending?: PendingRow | undefined
  readonly condition?: string | undefined
  readonly binds?: BoundWrite | undefined
  readonly refused?: string | undefined
  readonly signInAsked?: string | undefined
  readonly runId?: string | undefined
  readonly answering: boolean
  readonly takeFocus: boolean
  readonly clock: Clock
  readonly onAnswer: (answer: Answering) => void
  readonly onFreshRead: () => void
}

export const ApprovalCard = (props: ApprovalCardProps): ReactElement => {
  const { approval, pending, condition, binds, refused, answering, takeFocus, clock } = props
  const form = useAnswerForm(approval, pending, props.onAnswer)
  const card = useRef<HTMLElement>(null)
  return (
    <section className="card" data-card="approval" aria-label="Approval" tabIndex={0} ref={card}>
      <CardHead takeFocus={takeFocus} condition={condition} />
      <Countdown approval={approval} clock={clock} />
      {binds === undefined ? null : <BoundWritePart write={binds} />}
      <AddresseeRows shows={approval.shows} />
      <CardValues values={otherShows(approval.shows)} />
      {approval.canChange.map((field) => (
        <ChangeField
          key={field}
          field={field}
          value={form.typed[field] ?? ''}
          onChange={form.setField(field)}
        />
      ))}
      <CommentField value={form.comment} onChange={form.setComment} />
      <AnswererField value={form.name} problem={form.nameProblem} onChange={form.setName} />
      <CardSaid
        refused={refused}
        signIn={props.signInAsked}
        runId={props.runId}
        card={card}
        onFreshRead={props.onFreshRead}
      />
      <CardButtons
        closed={pending === undefined || answering}
        onApprove={() => {
          form.send('approved')
        }}
        onDecline={() => {
          form.send('declined')
        }}
      />
    </section>
  )
}
