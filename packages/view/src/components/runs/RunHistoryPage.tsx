import type { ReactElement } from 'react'

import type { RunHistoryModel } from '../../hooks/runs/use-run-history.js'
import type { AppModel } from '../../hooks/use-app.js'
import {
  rowOfFound,
  rowOfRun,
  runHistory,
  type HistoryRow,
} from '../../state/search/run-history.js'
import { searching } from '../../state/search/run-search.js'
import { RunFilters } from './RunFilters.js'
import { RunNotes } from './RunNotes.js'
import { RunLists } from './RunLists.js'
import { StatusChips } from './StatusChips.js'
import type { RunSearchState } from './use-run-search.js'

export interface RunHistoryPageProps {
  readonly model: AppModel
  readonly search: RunSearchState
  readonly history: RunHistoryModel
  readonly waiting: ReadonlySet<string>
}

const rowsOf = (model: AppModel, search: RunSearchState): readonly HistoryRow[] =>
  searching(search.filters) ? (search.found ?? []).map(rowOfFound) : model.state.runs.map(rowOfRun)

/** Run history: every run, newest first, the ones that need you on top, and one run's drawer. */
export const RunHistoryPage = ({
  model,
  search,
  history,
  waiting,
}: RunHistoryPageProps): ReactElement => {
  const rows = rowsOf(model, search)
  const list = runHistory(rows, waiting, history.text)
  const open = rows.find(({ id }) => id === history.open?.id)
  const empty = list.needs.length + list.rest.length === 0
  return (
    <main className="page runs" data-page="runs">
      <header className="page-head">
        <h1 tabIndex={-1} data-page-title="runs">
          Run history
        </h1>
        <p className="lede">Find a run and open it: see why it stopped, then replay or watch it.</p>
      </header>
      <RunFilters
        agents={model.state.agents.map(({ agent }) => agent)}
        search={search}
        history={history}
      />
      <StatusChips search={search} rows={model.state.runs.map(rowOfRun)} />
      <RunNotes
        search={search}
        history={history}
        none={rows.length === 0 && !searching(search.filters)}
        unmatched={empty}
      />
      <RunLists list={list} open={open} model={model} search={search} history={history} />
    </main>
  )
}
