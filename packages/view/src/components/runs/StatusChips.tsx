import type { ReactElement } from 'react'

import { STATUS_CHIPS } from '../../state/search/run-history.js'
import { withFilter } from '../../state/search/run-search.js'
import type { RunSearchState } from './use-run-search.js'

export interface StatusChipsProps {
  readonly search: RunSearchState
}

/** One chip per run status; pressing one asks the guard's run search for it, pressing it again clears it. */
export const StatusChips = ({ search }: StatusChipsProps): ReactElement => (
  <div className="status-chips" role="group" aria-label="Status">
    {STATUS_CHIPS.map((status) => {
      const on = search.filters.status === status
      return (
        <button
          key={status}
          type="button"
          aria-pressed={on}
          data-status-chip={status}
          onClick={() => {
            search.setFilters(withFilter(search.filters, 'status', on ? '' : status))
          }}
        >
          {status}
        </button>
      )
    })}
  </div>
)
