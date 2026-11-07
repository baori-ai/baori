import type { ReactElement } from 'react'

import type { RailRow } from '../state/run-rows.js'
import { actorWords } from '../state/actor.js'
import { durationText, moneyText } from '../state/selectors.js'

export interface RunRowProps {
  readonly row: RailRow
  readonly selected: boolean
  readonly onSelect: (row: RailRow) => void
}

const attentionWords = new Set(['failed', 'stopped', 'parked', 'waiting'])

const stateClass = (state: string): string =>
  attentionWords.has(state) ? 'is-attention' : `is-${state}`

const stateWord = (row: RailRow): string =>
  row.rank === 'pending' ? 'approval waiting' : row.state

export const RunRow = ({ row, selected, onSelect }: RunRowProps): ReactElement => (
  <li>
    <button
      type="button"
      className={`rail-item ${stateClass(row.state)} ${selected ? 'is-selected' : ''}`}
      aria-current={selected ? 'true' : undefined}
      data-run={row.id}
      data-state={row.state}
      onClick={() => {
        onSelect(row)
      }}
    >
      <span className="rail-line">
        <span className="rail-state">{stateWord(row)}</span>
        <span className="rail-id">{row.id.slice(-6)}</span>
      </span>
      <span className="rail-line rail-facts">
        <span>{durationText(row.durationMs)}</span>
        <span>{moneyText(row.spend, row.currency)}</span>
      </span>
      <span className="rail-line rail-actor" title={row.reason}>
        {actorWords(row.actor)}
      </span>
    </button>
  </li>
)
