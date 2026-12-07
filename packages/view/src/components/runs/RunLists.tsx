import type { ReactElement } from 'react'

import type { RunHistoryModel } from '../../hooks/runs/use-run-history.js'
import type { AppModel } from '../../hooks/use-app.js'
import type { HistoryList, HistoryRow } from '../../state/search/run-history.js'
import { RunDrawer } from './RunDrawer.js'
import { RunTable } from './RunTable.js'
import type { RunSearchState } from './use-run-search.js'

export interface RunListsProps {
  readonly list: HistoryList
  readonly open: HistoryRow | undefined
  readonly model: AppModel
  readonly search: RunSearchState
  readonly history: RunHistoryModel
}

/** Replay or watch a run: select it on the shared model, then show the Living view. */
const watcher =
  (model: AppModel) =>
  (row: HistoryRow): void => {
    void model.actions.select({ id: row.id, state: row.status, pendingApprovals: 0 })
    globalThis.location.hash = '#living-view'
  }

/** The runs that need you, then every other run, the next page on request, and the open run's drawer. */
export const RunLists = ({ list, open, model, search, history }: RunListsProps): ReactElement => (
  <div className="runs-grid">
    <div>
      {list.needs.length === 0 ? null : (
        <RunTable
          label={`Needs you · ${String(list.needs.length)}`}
          rows={list.needs}
          open={open?.id}
          onOpen={history.openRun}
        />
      )}
      {list.rest.length === 0 ? null : (
        <RunTable label="All runs" rows={list.rest} open={open?.id} onOpen={history.openRun} />
      )}
      {search.next === '' ? null : (
        <button type="button" className="action" disabled={search.busy} onClick={search.more}>
          More runs
        </button>
      )}
    </div>
    {open === undefined ? null : (
      <RunDrawer
        row={open}
        history={history}
        description={search.codes?.find(({ code }) => code === open.errorCode)?.description}
        onWatch={watcher(model)}
      />
    )}
  </div>
)
