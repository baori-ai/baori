import type { ReactElement } from 'react'

import { useReplay } from '../../hooks/shell/use-replay.js'
import type { AppModel } from '../../hooks/use-app.js'

export interface ReplayButtonProps {
  readonly model: AppModel
}

/** Replays the run that has ended on screen. The run list cannot: choosing the run it already shows sends no change. */
export const ReplayButton = ({ model }: ReplayButtonProps): ReactElement | null => {
  const { offered, open } = useReplay(model)
  if (!offered) return null
  return (
    <button type="button" className="quiet" data-replay="yes" onClick={open}>
      Replay
    </button>
  )
}
