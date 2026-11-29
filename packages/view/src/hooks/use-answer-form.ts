import { useState } from 'react'

import { heldName, holdName } from '../data/answerer.js'
import { tabStoreOf } from '../data/key-hold.js'
import { changeOf, fieldText, type Typed } from '../state/answer.js'
import { startAt } from '../state/paths/dotted-path.js'
import type { PendingRow } from '../state/run-rows.js'
import type { ApprovalState } from '../state/run-state.js'
import type { Answering } from './use-actions.js'

const startingText = (approval: ApprovalState): Typed =>
  Object.fromEntries(
    approval.canChange.map((field) => [field, fieldText(proposedFor(approval, field))]),
  )

const proposedFor = (approval: ApprovalState, field: string): unknown =>
  startAt(approval.proposed, approval.shows, field)

const flatProposed = (approval: ApprovalState): Readonly<Record<string, unknown>> =>
  Object.fromEntries(approval.canChange.map((field) => [field, proposedFor(approval, field)]))

const NO_NAME = 'Type your name as approvers.json has it, then answer.'

const commentPart = (typed: string): { readonly comment?: string } =>
  typed.trim() === '' ? {} : { comment: typed.trim() }

export interface AnswerForm {
  readonly typed: Typed
  readonly comment: string
  readonly name: string
  readonly nameProblem: string | undefined
  readonly setName: (value: string) => void
  readonly setField: (field: string) => (value: string) => void
  readonly setComment: (value: string) => void
  readonly send: (decision: Answering['decision']) => void
}

interface Answerer {
  readonly name: string
  readonly nameProblem: string | undefined
  readonly setName: (value: string) => void
  readonly named: () => string | undefined
}

/** The person's approvers name: held for the tab, asked for when blank. */
function useAnswerer(): Answerer {
  const [name, setTypedName] = useState(() => heldName(tabStoreOf(globalThis)))
  const [nameProblem, setNameProblem] = useState<string | undefined>(undefined)
  return {
    name,
    nameProblem,
    setName: (value) => {
      setTypedName(value)
      setNameProblem(undefined)
    },
    named: () => {
      const by = name.trim()
      if (by === '') {
        setNameProblem(NO_NAME)
        return undefined
      }
      holdName(by, tabStoreOf(globalThis))
      return by
    },
  }
}

/** What a person has typed on the card, and the answer it makes. */
export function useAnswerForm(
  approval: ApprovalState,
  pending: PendingRow | undefined,
  onAnswer: (answer: Answering) => void,
): AnswerForm {
  const [typed, setTyped] = useState<Typed>(() => startingText(approval))
  const [comment, setComment] = useState('')
  const { named, ...answerer } = useAnswerer()
  return {
    typed,
    comment,
    ...answerer,
    setComment,
    setField: (field) => (value) => {
      setTyped({ ...typed, [field]: value })
    },
    send: (decision) => {
      if (pending === undefined) return
      const by = named()
      if (by === undefined) return
      const change = decision === 'approved' ? changeOf(typed, flatProposed(approval)) : {}
      onAnswer({
        id: pending.id,
        revision: pending.revision,
        decision,
        change,
        by,
        ...commentPart(comment),
      })
    },
  }
}
