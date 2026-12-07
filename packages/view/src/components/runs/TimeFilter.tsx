import type { ReactElement } from 'react'

import { fromOf, TIME_CHOICES, type TimeChoice } from '../../state/search/run-history.js'
import { withFilter } from '../../state/search/run-search.js'
import type { RunSearchState } from './use-run-search.js'

export interface TimeFilterProps {
  readonly search: RunSearchState
}

const timeOf = (from: string): TimeChoice =>
  TIME_CHOICES.find(({ id }) => fromOf(id, new Date()) === from)?.id ?? ''

/** The time choice: today, the last 7 or 30 days, as the guard run search's from filter. */
export const TimeFilter = ({ search }: TimeFilterProps): ReactElement => (
  <label>
    <span>Time</span>
    <select
      aria-label="Time"
      value={timeOf(search.filters.from)}
      onChange={(event) => {
        const from = fromOf(event.target.value as TimeChoice, new Date())
        search.setFilters(withFilter(search.filters, 'from', from))
      }}
    >
      {TIME_CHOICES.map(({ id, label }) => (
        <option key={id} value={id}>
          {label}
        </option>
      ))}
    </select>
  </label>
)
