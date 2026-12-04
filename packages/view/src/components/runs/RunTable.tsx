import type { ReactElement } from 'react'

import type { HistoryRow } from '../../state/search/run-history.js'

export interface RunTableProps {
  readonly label: string
  readonly rows: readonly HistoryRow[]
  readonly open: string | undefined
  readonly onOpen: (row: HistoryRow) => void
}

/** One list of runs, each a button that opens its drawer: agent, status, when and the run id. */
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
            <span className="run-agent">{row.agent}</span>
            <span className="run-status">{row.errorCode ?? row.status}</span>
            <span className="run-when">{row.created.replace('T', ' ').slice(0, 16)}</span>
            <span className="mono">{row.id}</span>
          </button>
        </li>
      ))}
    </ul>
  </section>
)
