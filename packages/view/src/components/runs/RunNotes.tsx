import type { ReactElement } from 'react'

import type { RunHistoryModel } from '../../hooks/runs/use-run-history.js'
import type { RunSearchState } from './use-run-search.js'

export interface RunNotesProps {
  readonly search: RunSearchState
  readonly history: RunHistoryModel
  /** No run is listed at all, before any filter. */
  readonly none: boolean
  /** Runs exist but none matches the filters and the search box. */
  readonly unmatched: boolean
}

/** Run history's one line when it is loading, failed, has no run, or no loaded run matches. */
export const RunNotes = ({
  search,
  history,
  none,
  unmatched,
}: RunNotesProps): ReactElement | null => {
  if (search.busy)
    return (
      <p className="quiet-line" role="status">
        Loading runs.
      </p>
    )
  if (search.problem !== undefined)
    return (
      <p className="page-error" role="alert">
        {search.problem}
        <button type="button" className="action" onClick={search.retry}>
          Try again
        </button>
      </p>
    )
  if (none)
    return <p className="quiet-line">No runs yet. Start one with Play in the Living view.</p>
  if (!unmatched) return null
  return (
    <p className="quiet-line">
      No loaded run matches.{' '}
      <button
        type="button"
        className="action"
        onClick={() => {
          history.setText('')
          search.clear()
        }}
      >
        Clear filters
      </button>
    </p>
  )
}
