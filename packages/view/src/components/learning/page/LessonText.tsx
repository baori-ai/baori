import type { ReactElement, Ref } from 'react'

import {
  entryName,
  originText,
  stateText,
  switchOf,
  type LearnedRow,
} from '../../../state/learning/learned.js'
import { lessonText } from '../../../state/learning/learned-words.js'

export interface LessonTextProps {
  readonly row: LearnedRow
  readonly open: boolean
  readonly detailsId: string
  readonly whyId: string
  readonly main: Ref<HTMLButtonElement>
  readonly onOpen: (id: string) => void
}

/** A lesson in plain words, its id as a quiet second line, its state, and under it why an off lesson stays off. */
export const LessonText = ({
  row,
  open,
  detailsId,
  whyId,
  main,
  onOpen,
}: LessonTextProps): ReactElement => {
  const text = lessonText(row)
  const { why, goBack } = switchOf(row)
  return (
    <div className="lesson-text">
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
        <span className="lesson-name">{text}</span>
        {text === entryName(row) ? null : (
          <span className="lesson-id" data-lesson-id="yes">
            {entryName(row)}
          </span>
        )}
        <span className="quiet-line">{`${stateText(row.state)} · ${originText(row.origin)}`}</span>
      </button>
      {why === undefined ? null : (
        <p id={whyId} className="quiet-line" data-lesson-why={goBack ? 'go-back' : 'none'}>
          {why}
        </p>
      )}
    </div>
  )
}
