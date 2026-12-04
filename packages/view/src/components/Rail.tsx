import type { ReactElement, ReactNode } from 'react'

import type { RailRow } from '../state/run-rows.js'
import type { AgentRow } from '../state/view-state.js'
import { AgentList } from './rail/AgentList.js'
import { Runs } from './rail/Runs.js'
import type { RunSearchState } from './rail/use-run-search.js'

export interface RailProps {
  readonly agents: readonly AgentRow[]
  readonly agent?: string | undefined
  readonly rows: readonly RailRow[]
  readonly runId?: string | undefined
  readonly onAgent: (agent: string) => void
  readonly onRun: (row: RailRow) => void
  readonly search?: RunSearchState | undefined
  /** The learned list and the See board, each in its own section below the runs. */
  readonly extra?: ReactNode
  /** The view shown alone, with no console sidebar to carry the Baori lockup, so the rail names Baori itself. */
  readonly named?: boolean | undefined
}

export const Rail = ({
  agents,
  agent,
  rows,
  runId,
  onAgent,
  onRun,
  search,
  extra,
  named = false,
}: RailProps): ReactElement => (
  <nav className="rail" aria-label="Agents and runs" tabIndex={0}>
    {named ? (
      <span className="brand" data-brand="yes">
        Baori
      </span>
    ) : null}
    <section>
      <h2 className="rail-title">Agents</h2>
      <AgentList agents={agents} agent={agent} onAgent={onAgent} />
    </section>
    <section>
      <h2 className="rail-title">Runs</h2>
      <Runs rows={rows} runId={runId} onRun={onRun} search={search} agents={agents} />
    </section>
    {extra}
  </nav>
)
