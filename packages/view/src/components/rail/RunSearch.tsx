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

/** The filter bar of the run list: agent, status, error code and time, each applied at once. */
export const RunSearch = ({ agents, search }: RunSearchProps): ReactElement => (
  <form
    className="run-search"
    aria-label="Search runs"
    onSubmit={(event) => {
      event.preventDefault()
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
  </form>
)
