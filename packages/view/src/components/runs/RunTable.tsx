import type { ReactElement } from 'react'

import {
  startedAt,
  statusWords,
  tookWords,
  whyStopped,
  type HistoryRow,
} from '../../state/search/run-history.js'
import { actorWords } from '../../state/actor.js'
import { Icon } from '../player/Icon.js'

export interface RunTableProps {
  readonly label: string
  readonly rows: readonly HistoryRow[]
  readonly open: string | undefined
  readonly onOpen: (row: HistoryRow) => void
}

const HEADS = ['Status', 'Run', 'Agent', 'Started (UTC)', 'Started by', 'Took'] as const

/** What each run's row says: its status chip, what happened, agent, when in UTC, who started it and how long. */
const RunFacts = ({ row }: { readonly row: HistoryRow }): ReactElement => (
  <>
    <span className="run-chip" data-tone={row.status}>
      <Icon name={statusWords(row.status).icon} className="nav-icon" />
      {statusWords(row.status).word}
    </span>
    <span className="run-what">
      <b>{whyStopped(row, undefined)}</b>
      <small className="mono">{row.id}</small>
    </span>
    <span className="run-agent">{row.agent}</span>
    <span className="run-when" data-run-started="yes">
      {startedAt(row.created)}
    </span>
    <span className="run-actor" data-run-actor="yes">
      {actorWords(row.actor)}
    </span>
    <span className="run-took">{tookWords(row.durationMs)}</span>
  </>
)

/** One list of runs under its column names, each a button that opens its drawer. */
export const RunTable = ({ label, rows, open, onOpen }: RunTableProps): ReactElement => (
  <section className="run-table" aria-label={label}>
    <h2 className="eyebrow">{label}</h2>
    <ul>
      <li className="run-heads">
        {HEADS.map((head) => (
          <span key={head}>{head}</span>
        ))}
      </li>
      {rows.map((row) => (
        <li key={row.id}>
          <button
            type="button"
            aria-expanded={row.id === open}
            data-run={row.id}
            data-state={row.status}
            onClick={() => {
              onOpen(row)
            }}
          >
            <RunFacts row={row} />
          </button>
        </li>
      ))}
    </ul>
  </section>
)
