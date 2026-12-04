import type { ReactElement } from 'react'

import {
  statusWords,
  tookWords,
  whyStopped,
  type HistoryRow,
} from '../../state/search/run-history.js'
import { Icon } from '../player/Icon.js'

export interface RunTableProps {
  readonly label: string
  readonly rows: readonly HistoryRow[]
  readonly open: string | undefined
  readonly onOpen: (row: HistoryRow) => void
}

/** One list of runs, each a button that opens its drawer: its status chip, what happened, agent, when and how long. */
export const RunTable = ({ label, rows, open, onOpen }: RunTableProps): ReactElement => (
  <section className="run-table" aria-label={label}>
    <h2 className="eyebrow">{label}</h2>
    <ul>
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
            <span className="run-chip" data-tone={row.status}>
              <Icon name={statusWords(row.status).icon} className="nav-icon" />
              {statusWords(row.status).word}
            </span>
            <span className="run-what">
              <b>{whyStopped(row, undefined)}</b>
              <small className="mono">{row.id}</small>
            </span>
            <span className="run-agent">{row.agent}</span>
            <span className="run-when">{row.created.replace('T', ' ').slice(0, 16)}</span>
            <span className="run-took">{tookWords(row.durationMs)}</span>
          </button>
        </li>
      ))}
    </ul>
  </section>
)
