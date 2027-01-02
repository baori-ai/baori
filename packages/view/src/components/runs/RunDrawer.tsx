import type { ReactElement } from 'react'

import type { RunHistoryModel } from '../../hooks/runs/use-run-history.js'
import { actorWords } from '../../state/actor.js'
import { durationText } from '../../state/selectors.js'
import { watchWord, whyStopped, type HistoryRow } from '../../state/search/run-history.js'
import { StartedAt } from './StartedAt.js'
import { StepSquares } from './StepSquares.js'

export interface RunDrawerProps {
  readonly row: HistoryRow
  readonly history: RunHistoryModel
  readonly description: string | undefined
  readonly onWatch: (row: HistoryRow) => void
}

/** One run's drawer: why it stopped, its steps as squares, its facts, and the way to replay or watch it. */
export const RunDrawer = ({ row, history, description, onWatch }: RunDrawerProps): ReactElement => (
  <aside className="run-drawer page-box" aria-label={`Run ${row.id}`} data-drawer={row.id}>
    <h2>{row.agent}</h2>
    <p>{whyStopped(row, description)}</p>
    <StepSquares squares={history.squares} />
    <dl className="run-facts">
      <dt>Status</dt>
      <dd>{row.status}</dd>
      <dt>Started</dt>
      <dd data-run-started="yes">
        <StartedAt created={row.created} />
      </dd>
      <dt>Started by</dt>
      <dd data-run-actor="yes">{actorWords(row.actor)}</dd>
      {row.durationMs === undefined ? null : (
        <>
          <dt>Took</dt>
          <dd>{durationText(row.durationMs)}</dd>
        </>
      )}
      <dt>Run id</dt>
      <dd className="mono">{row.id}</dd>
    </dl>
    <div className="needs-moves">
      <button
        type="button"
        className="action primary"
        onClick={() => {
          onWatch(row)
        }}
      >
        {watchWord(row.status)}
      </button>
      <button type="button" className="action" onClick={history.close}>
        Close
      </button>
    </div>
  </aside>
)
