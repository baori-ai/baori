import type { ReactElement } from 'react'

import type { RailRow } from '../state/run-rows.js'
import type { AgentRow } from '../state/view-state.js'
import { RunRow } from './RunRow.js'

export interface RailProps {
  readonly agents: readonly AgentRow[]
  readonly agent?: string | undefined
  readonly rows: readonly RailRow[]
  readonly runId?: string | undefined
  readonly onAgent: (agent: string) => void
  readonly onRun: (row: RailRow) => void
}

export const Rail = ({ agents, agent, rows, runId, onAgent, onRun }: RailProps): ReactElement => (
  <nav className="rail" aria-label="Agents and runs">
    <span className="brand">Baori</span>
    <section>
      <h2 className="rail-title">Agents</h2>
      <ul className="rail-list">
        {agents.map(({ agent: name, module }) => (
          <li key={name}>
            <button
              type="button"
              className={`rail-item ${name === agent ? 'is-selected' : ''}`}
              aria-current={name === agent ? 'true' : undefined}
              onClick={() => {
                onAgent(name)
              }}
            >
              <span className="rail-line">
                <span>{name}</span>
                <span className="rail-id">{module ?? 'no module'}</span>
              </span>
            </button>
          </li>
        ))}
      </ul>
    </section>
    <section>
      <h2 className="rail-title">Runs</h2>
      <ul className="rail-list" data-rail="runs">
        {rows.map((row) => (
          <RunRow key={row.id} row={row} selected={row.id === runId} onSelect={onRun} />
        ))}
      </ul>
    </section>
  </nav>
)
