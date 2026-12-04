/** @jsxRuntime automatic */
/** @jsxImportSource react */
import type { ReactElement } from 'react'

import type { RailRow } from '../../state/run-rows.js'
import type { FoundRun } from '../../state/search/run-search.js'
import type { RailProps } from '../Rail.js'
import { RunRow } from '../RunRow.js'
import { FoundRows } from './FoundRows.js'
import { RunSearch } from './RunSearch.js'
import { SearchNote } from './SearchNote.js'

const railRowOf = (row: FoundRun): RailRow => ({
  id: row.id,
  agent: row.agent,
  state: row.state,
  created: row.created,
  durationMs: 0,
  spend: row.cost.unknown === true ? null : row.cost.amount,
  pendingApprovals: 0,
  rank: 'rest',
})

/** The runs of the rail, or the runs a search found. */
export type RunsProps = Pick<RailProps, 'agents' | 'rows' | 'runId' | 'onRun' | 'search'>

export const Runs = ({ agents, rows, runId, onRun, search }: RunsProps): ReactElement => (
  <>
    {search === undefined ? null : (
      <RunSearch agents={agents.map(({ agent: name }) => name)} search={search} />
    )}
    {search === undefined ? null : <SearchNote search={search} />}
    {search?.found === undefined ? (
      <ul className="rail-list" data-rail="runs">
        {rows.map((row) => (
          <RunRow key={row.id} row={row} selected={row.id === runId} onSelect={onRun} />
        ))}
      </ul>
    ) : (
      <FoundRows
        found={search.found}
        next={search.next}
        busy={search.busy}
        runId={runId}
        onRun={(id) => {
          const found = search.found?.find((row) => row.id === id)
          if (found !== undefined) onRun(railRowOf(found))
        }}
        onMore={search.more}
      />
    )}
  </>
)
