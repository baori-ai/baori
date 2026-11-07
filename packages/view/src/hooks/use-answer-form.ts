import { useState } from 'react'

import { changeOf, fieldText, type Typed } from '../state/answer.js'
import type { PendingRow } from '../state/run-rows.js'
import type { ApprovalState } from '../state/run-state.js'
import type { Answering } from './use-actions.js'

const startingText = (approval: ApprovalState): Typed =>
  Object.fromEntries(
    approval.canChange.map((field) => [field, fieldText(approval.proposed[field])]),
  )

const commentPart = (typed: string): { readonly comment?: string } =>
  typed.trim() === '' ? {} : { comment: typed.trim() }

export interface AnswerForm {
  readonly typed: Typed
  readonly comment: string
  readonly setField: (field: string) => (value: string) => void
  readonly setComment: (value: string) => void
  readonly send: (decision: Answering['decision']) => void
}

/** What a person has typed on the card, and the answer it makes. */
export function useAnswerForm(
  approval: ApprovalState,
  pending: PendingRow | undefined,
  onAnswer: (answer: Answering) => void,
): AnswerForm {
  const [typed, setTyped] = useState<Typed>(() => startingText(approval))
  const [comment, setComment] = useState('')
  return {
    typed,
    comment,
    setComment,
    setField: (field) => (value) => {
      setTyped({ ...typed, [field]: value })
    },
    send: (decision) => {
      if (pending === undefined) return
      const change = decision === 'approved' ? changeOf(typed, approval.proposed) : {}
      onAnswer({
        id: pending.id,
        revision: pending.revision,
        decision,
        change,
        ...commentPart(comment),
      })
    },
  }
}
