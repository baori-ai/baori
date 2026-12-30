import type { ReactElement } from 'react'

import type { BudgetPark } from '../../state/budget/park.js'
import { BudgetCard } from './card/budget/BudgetCard.js'
import type { SidePanelProps } from './SidePanel.js'

export interface BudgetPartProps {
  readonly panel: SidePanelProps
  readonly park?: BudgetPark | undefined
}

/** The card of a run parked at its budget, on its own step: live it takes an answer, in a replay it shows one. */
export const BudgetPart = ({ panel, park }: BudgetPartProps): ReactElement | null => {
  const { state, path, actions } = panel
  const held = park ?? state.run.budget
  const runId = state.runId
  if (held?.path !== path || runId === undefined) return null
  return (
    <BudgetCard
      key={`${runId}-${String(held.limit)}`}
      park={held}
      live={!state.replay && state.run.status === 'waiting'}
      refused={state.settleRefused}
      settling={state.settling}
      onRaise={(limit) => {
        void actions.budget(runId, { raise: limit })
      }}
      onFinish={() => {
        void actions.budget(runId, { finish: true })
      }}
      onStop={() => {
        void actions.budget(runId, { stop: true })
      }}
    />
  )
}
