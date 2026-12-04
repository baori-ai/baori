/** @jsxRuntime automatic */
/** @jsxImportSource react */
import type { ReactElement } from 'react'

import { ErrorCodes } from './ErrorCodes.js'
import { Picker } from './Picker.js'
import { Time } from './Time.js'
import type { RunSearchState } from './use-run-search.js'

const STATUSES = ['running', 'waiting', 'parked', 'completed', 'stopped', 'failed']

export interface RunSearchProps {
  readonly agents: readonly string[]
  readonly search: RunSearchState
}

/**
 * The filter bar of the run list: agent, status, error code and time, each applied at once. Enter in a field submits
 * through the form action prop (RL-d29d), by way of the unseen default button that the time fields need for it. The
 * filters are controlled state, so the reset after the action keeps every chosen filter.
 */
export const RunSearch = ({ agents, search }: RunSearchProps): ReactElement => (
  <form
    className="run-search"
    aria-label="Search runs"
    action={() => {
      search.setFilters(search.filters)
    }}
  >
    <Picker id="agent" label="Agent" search={search}>
      {agents.map((agent) => (
        <option key={agent} value={agent}>
          {agent}
        </option>
      ))}
    </Picker>
    <Picker id="status" label="Status" search={search}>
      {STATUSES.map((status) => (
        <option key={status} value={status}>
          {status}
        </option>
      ))}
    </Picker>
    <ErrorCodes search={search} />
    <Time id="from" label="From" search={search} />
    <Time id="to" label="To" search={search} />
    <button type="submit" className="sr-only" tabIndex={-1}>
      Search runs
    </button>
  </form>
)
