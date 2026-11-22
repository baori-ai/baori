import type { ReactElement } from 'react'

import { LEARNED_WORDS, type EntryAction, type LearnedRow } from '../../state/learning/learned.js'
import { ChangeButton } from './ChangeButton.js'

export interface EntryButtonsProps {
  readonly row: LearnedRow
  readonly listId: string
  readonly open: boolean
  readonly busy: boolean
  readonly focus?: string | undefined
  readonly onVersions: (id: string) => void
  readonly onChange: (id: string, action: EntryAction) => void
}

/** A learned entry's actions: its earlier versions, switch off and undo to the earlier version. */
export const EntryButtons = (props: EntryButtonsProps): ReactElement => {
  const { row, busy } = props
  return (
    <div className="learned-actions">
      <button
        type="button"
        className="decline"
        aria-expanded={props.open}
        aria-controls={props.listId}
        onClick={() => {
          props.onVersions(row.id)
        }}
      >
        {props.open ? LEARNED_WORDS.hideVersions : LEARNED_WORDS.versions}
      </button>
      <ChangeButton
        row={row}
        action="off"
        disabled={busy || row.state === 'off'}
        focus={props.focus}
        onChange={props.onChange}
      />
      <ChangeButton
        row={row}
        action="undo"
        disabled={busy || row.version < 2}
        focus={props.focus}
        onChange={props.onChange}
      />
    </div>
  )
}
