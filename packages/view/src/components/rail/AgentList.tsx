import type { ReactElement } from 'react'

import type { AgentRow } from '../../state/view-state.js'

export interface AgentListProps {
  readonly agents: readonly AgentRow[]
  readonly agent?: string | undefined
  readonly onAgent: (agent: string) => void
}

export const AgentList = ({ agents, agent, onAgent }: AgentListProps): ReactElement => (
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
)
