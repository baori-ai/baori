import type { ReactElement } from 'react'

import { switchOf, type EntryAction, type LearnedRow } from '../../../state/learning/learned.js'
import { lessonText } from '../../../state/learning/learned-words.js'

export interface LessonSwitchProps {
  readonly row: LearnedRow
  readonly busy: boolean
  readonly onChange: (id: string, action: EntryAction) => void
  /** The id of the line under the lesson text that says why an off lesson's switch is held. */
  readonly whyId: string
}

/**
 * One lesson's switch, on or off only as the guard confirmed it. A lesson in use switches off through step-up; an
 * off lesson's switch is greyed and disabled, described by the plain line why under its text, as it comes back
 * only through Go back.
 */
export const LessonSwitch = ({ row, busy, onChange, whyId }: LessonSwitchProps): ReactElement => {
  const sw = switchOf(row)
  return (
    <button
      type="button"
      role="switch"
      className="toggle"
      aria-checked={sw.on}
      aria-label={`In use: ${lessonText(row)}`}
      aria-describedby={sw.why === undefined ? undefined : whyId}
      disabled={!sw.can || busy}
      data-lesson-switch={row.id}
      onClick={() => {
        onChange(row.id, 'off')
      }}
    />
  )
}
