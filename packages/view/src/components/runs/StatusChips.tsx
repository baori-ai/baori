import type { ReactElement } from 'react'

import { chipLabel, STATUS_CHIPS, type HistoryRow } from '../../state/search/run-history.js'
import { withFilter } from '../../state/search/run-search.js'
import type { RunSearchState } from './use-run-search.js'

export interface StatusChipsProps {
  readonly search: RunSearchState
  /** The loaded runs, for each chip's count. */
  readonly rows: readonly HistoryRow[]
}

/** One toggle group: All, then one chip per run status in plain words with its count; one is always pressed. */
export const StatusChips = ({ search, rows }: StatusChipsProps): ReactElement => (
  <div className="status-chips" role="group" aria-label="Status">
    {STATUS_CHIPS.map((status) => (
      <button
        key={status === '' ? 'all' : status}
        type="button"
        aria-pressed={search.filters.status === status}
        data-status-chip={status === '' ? 'all' : status}
        onClick={() => {
          search.setFilters(withFilter(search.filters, 'status', status))
        }}
      >
        {chipLabel(status, rows)}
      </button>
    ))}
  </div>
)
