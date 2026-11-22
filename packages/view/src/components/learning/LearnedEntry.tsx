import { useId, type ReactElement } from 'react'

import {
  entryName,
  stateText,
  type EntryAction,
  type LearnedRow,
  type OpenVersions,
} from '../../state/learning/learned.js'
import { EntryButtons } from './EntryButtons.js'
import { EntryVersions } from './EntryVersions.js'
import { LearnedFacts } from './LearnedFacts.js'

export interface LearnedEntryProps {
  readonly row: LearnedRow
  readonly versions?: OpenVersions | undefined
  readonly busy?: string | undefined
  readonly focus?: string | undefined
  readonly problem?: string | undefined
  readonly onVersions: (id: string) => void
  readonly onChange: (id: string, action: EntryAction) => void
}

/** One learned entry: its name and state in words, its facts, its actions, a refusal and its earlier versions. */
export const LearnedEntry = (props: LearnedEntryProps): ReactElement => {
  const { row, versions, problem } = props
  const listId = useId()
  return (
    <li className="learned-entry" data-entry={row.id} data-state={row.state}>
      <p className="learned-entry-name">
        <span>{entryName(row)}</span>{' '}
        <span data-label={stateText(row.state)}>{stateText(row.state)}</span>
      </p>
      <LearnedFacts row={row} />
      <EntryButtons
        row={row}
        listId={listId}
        open={versions !== undefined}
        busy={props.busy !== undefined}
        focus={props.focus}
        onVersions={props.onVersions}
        onChange={props.onChange}
      />
      {problem === undefined ? null : (
        <p className="said" role="alert" data-entry-problem="yes">
          {problem}
        </p>
      )}
      {versions === undefined ? null : <EntryVersions id={listId} versions={versions} />}
    </li>
  )
}
