import { useEffect, useId, useRef, type ReactElement } from 'react'

import type { Learned } from '../../../hooks/learning/use-learned.js'
import {
  entryName,
  focusKey,
  originText,
  stateText,
  type LearnedRow,
} from '../../../state/learning/learned.js'
import { LessonDetails } from './LessonDetails.js'
import { LessonSwitch } from './LessonSwitch.js'

export interface LessonRowProps {
  readonly row: LearnedRow
  readonly learned: Learned
  readonly open: boolean
  readonly onOpen: (id: string) => void
}

const problemOf = ({ state }: Learned, id: string): string | undefined =>
  state.focus === focusKey(id, 'undo') || state.focus === focusKey(id, 'off')
    ? state.problem
    : undefined

/** One lesson: its switch, its name and state in plain words, a refusal, and its details on click. */
export const LessonRow = ({ row, learned, open, onOpen }: LessonRowProps): ReactElement => {
  const { state } = learned
  const detailsId = useId()
  const main = useRef<HTMLButtonElement>(null)
  const problem = problemOf(learned, row.id)
  useEffect(() => {
    if (state.focus === focusKey(row.id, 'off')) main.current?.focus()
  }, [state.focus, row.id])
  return (
    <li className="lesson-row" data-lesson={row.id} data-state={row.state}>
      <LessonSwitch row={row} busy={state.busy !== undefined} onChange={learned.change} />
      <button
        type="button"
        className="lesson-main"
        ref={main}
        aria-expanded={open}
        aria-controls={open ? detailsId : undefined}
        onClick={() => {
          onOpen(row.id)
        }}
      >
        <span className="lesson-name">{entryName(row)}</span>
        <span className="quiet-line">{`${stateText(row.state)} · ${originText(row.origin)}`}</span>
      </button>
      {problem === undefined ? null : (
        <p className="said" role="alert" data-lesson-problem="yes">
          {problem}
        </p>
      )}
      {open ? <LessonDetails id={detailsId} row={row} state={state} learned={learned} /> : null}
    </li>
  )
}
