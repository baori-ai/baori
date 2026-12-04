/** @jsxRuntime automatic */
/** @jsxImportSource react */
import type { ReactElement } from 'react'

import { withFilter } from '../../state/search/run-search.js'
import type { FilterProps } from './Picker.js'

/** One labelled time of the filter bar, read as UTC. */
export const Time = ({ id, label, search }: Omit<FilterProps, 'children'>): ReactElement => (
  <label className="search-filter" htmlFor={`search-${id}`}>
    <span>{label}</span>
    <input
      id={`search-${id}`}
      type="datetime-local"
      value={search.filters[id].slice(0, 16)}
      onChange={(event) => {
        const value = event.target.value === '' ? '' : `${event.target.value}:00Z`
        search.setFilters(withFilter(search.filters, id, value))
      }}
    />
  </label>
)
