import type { ReactElement } from 'react'

import { costText, type FoundRun } from '../../state/search/run-search.js'

export interface FoundRowsProps {
  readonly found: readonly FoundRun[]
  readonly next: string
  readonly runId?: string | undefined
  readonly onRun: (id: string) => void
  readonly onMore: () => void
}

/** The runs a search found, each opening its run, with the next page on request. */
export const FoundRows = ({ found, next, runId, onRun, onMore }: FoundRowsProps): ReactElement => (
  <ul className="rail-list" data-rail="found">
    {found.map((run) => {
      const cost = costText(run.cost)
      return (
        <li key={run.id}>
          <button
            type="button"
            className={`rail-item ${run.id === runId ? 'is-selected' : ''}`}
            onClick={() => {
              onRun(run.id)
            }}
          >
            <span className="rail-line">
              <span>{run.agent}</span>
              <span className="rail-id">{run.errorCode ?? run.status}</span>
              <span title={cost.reason}>{cost.text}</span>
            </span>
          </button>
        </li>
      )
    })}
    {next === '' ? null : (
      <li>
        <button type="button" className="rail-item" onClick={onMore}>
          More runs
        </button>
      </li>
    )}
  </ul>
)
