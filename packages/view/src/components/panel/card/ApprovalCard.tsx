import { useState, type ReactElement } from 'react'

import type { Clock } from '../../../data/clock.js'
import type { Answering } from '../../../hooks/use-actions.js'
import { changeOf, fieldText, type Typed } from '../../../state/answer.js'
import type { PendingRow } from '../../../state/run-rows.js'
import type { ApprovalState } from '../../../state/run-state.js'
import { CardButtons } from './CardButtons.js'
import { CardHead } from './CardHead.js'
import { CardRefusal } from './CardRefusal.js'
import { CardValues } from './CardValues.js'
import { ChangeField } from './ChangeField.js'
import { Countdown } from './Countdown.js'
import { Fact } from '../detail/Fact.js'

export interface ApprovalCardProps {
  readonly approval: ApprovalState
  readonly pending?: PendingRow | undefined
  readonly condition?: string | undefined
  readonly willChange?: string | undefined
  readonly refused?: string | undefined
  readonly answering: boolean
  readonly takeFocus: boolean
  readonly clock: Clock
  readonly onAnswer: (answer: Answering) => void
  readonly onFreshRead: () => void
}

const startingText = (approval: ApprovalState): Typed =>
  Object.fromEntries(
    approval.canChange.map((field) => [field, fieldText(approval.proposed[field])]),
  )

export const ApprovalCard = (props: ApprovalCardProps): ReactElement => {
  const { approval, pending, condition, willChange, refused, answering, takeFocus, clock } = props
  const [typed, setTyped] = useState<Typed>(() => startingText(approval))
  const setField = (field: string) => (value: string) => {
    setTyped({ ...typed, [field]: value })
  }
  const send = (decision: Answering['decision']): void => {
    if (pending === undefined) return
    const change = decision === 'approved' ? changeOf(typed, approval.proposed) : {}
    props.onAnswer({ id: pending.id, revision: pending.revision, decision, change })
  }
  return (
    <section className="card" data-card="approval" aria-label="Approval">
      <CardHead takeFocus={takeFocus} condition={condition} />
      <Countdown approval={approval} clock={clock} />
      {willChange === undefined ? null : <Fact label="What will change" value={willChange} />}
      <CardValues values={approval.shows} />
      {approval.canChange.map((field) => (
        <ChangeField
          key={field}
          field={field}
          value={typed[field] ?? ''}
          onChange={setField(field)}
        />
      ))}
      {refused === undefined ? null : (
        <CardRefusal refused={refused} onFreshRead={props.onFreshRead} />
      )}
      <CardButtons
        closed={pending === undefined || answering}
        onApprove={() => {
          send('approved')
        }}
        onDecline={() => {
          send('declined')
        }}
      />
    </section>
  )
}
