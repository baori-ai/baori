import type { ReactElement } from 'react'

import type { HistoryRow } from '../../state/search/run-history.js'
import { RunFacts } from './RunFacts.js'

export interface RunTableProps {
  readonly label: string
  readonly rows: readonly HistoryRow[]
  readonly open: string | undefined
  readonly onOpen: (row: HistoryRow) => void
}

const HEADS = ['Status', 'Run', 'Agent', 'Started (UTC)', 'Started by', 'Took'] as const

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
