import { useId, type ReactElement } from 'react'

import {
  entryName,
  switchOf,
  type EntryAction,
  type LearnedRow,
} from '../../../state/learning/learned.js'

export interface LessonSwitchProps {
  readonly row: LearnedRow
  readonly busy: boolean
  readonly onChange: (id: string, action: EntryAction) => void
}

/**
 * One lesson's switch, on or off only as the guard confirmed it. A lesson in use switches off through step-up; an
 * off lesson's switch is greyed and disabled, with one plain line why, as it comes back only through Go back.
 */
export const LessonSwitch = ({ row, busy, onChange }: LessonSwitchProps): ReactElement => {
  const sw = switchOf(row)
  const whyId = useId()
  return (
    <div className="lesson-switch">
      <button
        type="button"
        role="switch"
        className="toggle"
        aria-checked={sw.on}
        aria-label={`In use: ${entryName(row)}`}
        aria-describedby={sw.why === undefined ? undefined : whyId}
        disabled={!sw.can || busy}
        data-lesson-switch={row.id}
        onClick={() => {
          onChange(row.id, 'off')
        }}
      />
      {sw.why === undefined ? null : (
        <p id={whyId} className="quiet-line" data-lesson-why={sw.goBack ? 'go-back' : 'none'}>
          {sw.why}
        </p>
      )}
    </div>
  )
}
