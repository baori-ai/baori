import type { ReactElement } from 'react'

import type { Learned } from '../../../hooks/learning/use-learned.js'
import {
  LEARNED_WORDS,
  switchOf,
  type LearnedRow,
  type LearnedState,
} from '../../../state/learning/learned.js'
import { ChangeButton } from '../ChangeButton.js'
import { EntryVersions } from '../EntryVersions.js'
import { LearnedFacts } from '../LearnedFacts.js'

export interface LessonDetailsProps {
  readonly id: string
  readonly row: LearnedRow
  readonly state: LearnedState
  readonly learned: Learned
}

/** A lesson's details: where it came from, its evidence, its versions, and Go back where the guard offers it. */
export const LessonDetails = ({ id, row, state, learned }: LessonDetailsProps): ReactElement => {
  const versions = state.versions?.id === row.id ? state.versions : undefined
  const listId = `${id}-versions`
  return (
    <div id={id} className="lesson-details" data-lesson-details={row.id}>
      <LearnedFacts row={row} />
      <div className="learned-actions">
        <button
          type="button"
          className="action"
          aria-expanded={versions !== undefined}
          aria-controls={listId}
          onClick={() => {
            learned.toggleVersions(row.id)
          }}
        >
          {versions === undefined ? LEARNED_WORDS.versions : LEARNED_WORDS.hideVersions}
        </button>
        {switchOf(row).goBack ? (
          <ChangeButton
            row={row}
            action="undo"
            words={LEARNED_WORDS.goBack}
            disabled={state.busy !== undefined}
            focus={state.focus}
            onChange={learned.change}
          />
        ) : null}
      </div>
      {versions === undefined ? null : <EntryVersions id={listId} versions={versions} />}
    </div>
  )
}
