import type { ReactElement } from 'react'

import { ParkedCard } from './card/parked/ParkedCard.js'
import type { SidePanelProps } from './SidePanel.js'

export interface ParkedPartProps {
  readonly panel: SidePanelProps
}

export const ParkedPart = ({ panel }: ParkedPartProps): ReactElement | null => {
  const { state, path, actions } = panel
  const parked = state.parked.find(({ runId, step }) => runId === state.runId && step === path)
  if (parked === undefined || state.replay) return null
  return (
    <ParkedCard
      parked={parked}
      refused={state.settleRefused}
      settling={state.settling}
      onSettle={(happened, output) => {
        const { runId, operationId } = parked
        void actions.settle({ runId, operationId, happened, ...(output && { output }) })
      }}
    />
  )
}
