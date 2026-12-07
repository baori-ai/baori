import type { ReactElement } from 'react'

import { withFilter } from '../../state/search/run-search.js'
import type { RunHistoryModel } from '../../hooks/runs/use-run-history.js'
import { TimeFilter } from './TimeFilter.js'
import type { RunSearchState } from './use-run-search.js'

export interface RunFiltersProps {
  readonly agents: readonly string[]
  readonly search: RunSearchState
  readonly history: RunHistoryModel
}

/** The search box filters the loaded rows here; the agent and time choices ask the guard's run search. */
export const RunFilters = ({ agents, search, history }: RunFiltersProps): ReactElement => (
  <div className="run-filters" role="search" aria-label="Find runs">
    <label>
      <span>Search runs</span>
      <input
        type="search"
        value={history.text}
        placeholder="Run id, agent or error"
        onChange={(event) => {
          history.setText(event.target.value)
        }}
      />
    </label>
    <label>
      <span>Agent</span>
      <select
        aria-label="Agent"
        value={search.filters.agent}
        onChange={(event) => {
          search.setFilters(withFilter(search.filters, 'agent', event.target.value))
        }}
      >
        <option value="">Every agent</option>
        {agents.map((agent) => (
          <option key={agent} value={agent}>
            {agent}
          </option>
        ))}
      </select>
    </label>
    <TimeFilter search={search} />
  </div>
)
