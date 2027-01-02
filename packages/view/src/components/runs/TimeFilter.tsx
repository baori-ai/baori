import type { ReactElement } from 'react'

import { withFilter } from '../../state/search/run-search.js'
import { fromOf, TIME_CHOICES, timeShown, type TimeChoice } from '../../state/search/run-times.js'
import type { RunSearchState } from './use-run-search.js'

export interface TimeFilterProps {
  readonly search: RunSearchState
}

/**
 * The time choice: today, the last 7 or 30 days, as the guard run search's from filter. A start that is none of them
 * shows as Since with its time, so a filtered list never reads Any time.
 */
export const TimeFilter = ({ search }: TimeFilterProps): ReactElement => {
  const { choice, since } = timeShown(search.filters.from, new Date())
  return (
    <label>
      <span>Time</span>
      <select
        aria-label="Time"
        value={choice}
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
        {since === undefined ? null : <option value="since">{since}</option>}
      </select>
    </label>
  )
}
