import type { ReactElement } from 'react'

import type { HeldMove } from '../../data/controls-api.js'

/** What every button of the release screen shares: whether a move is under way, and what acts. */
export interface HeldActs {
  readonly busy: boolean
  readonly onAct: (move: HeldMove, runs: readonly string[]) => void
}

export interface HeldActProps {
  readonly label: string
  readonly move: HeldMove
  readonly runs: readonly string[]
  readonly screen: HeldActs
}

/** One release or cancel button of the release screen, for the runs named, or every held run when none is. */
export const HeldAct = ({ label, move, runs, screen }: HeldActProps): ReactElement => (
  <button
    type="button"
    className="quiet"
    disabled={screen.busy}
    data-held-act={move}
    onClick={() => {
      screen.onAct(move, runs)
    }}
  >
    {label}
  </button>
)
