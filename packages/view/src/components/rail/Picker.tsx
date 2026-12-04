/** @jsxRuntime automatic */
/** @jsxImportSource react */
import type { ReactElement } from 'react'

import { withFilter, type RunFilters } from '../../state/search/run-search.js'
import type { RunSearchState } from './use-run-search.js'

export interface FilterProps {
  readonly id: keyof RunFilters
  readonly label: string
  readonly search: RunSearchState
  readonly children: ReactElement | readonly ReactElement[]
}

/** One labelled select of the filter bar, applied at once. */
export const Picker = ({ id, label, search, children }: FilterProps): ReactElement => (
  <label className="search-filter" htmlFor={`search-${id}`}>
    <span>{label}</span>
    <select
      id={`search-${id}`}
      value={search.filters[id]}
      onChange={(event) => {
        search.setFilters(withFilter(search.filters, id, event.target.value))
      }}
    >
      <option value="">any</option>
      {children}
    </select>
  </label>
)
