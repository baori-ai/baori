import type { ReactElement } from 'react'

import type { AppModel } from '../../hooks/use-app.js'
import { CreditsCard } from './CreditsCard.js'
import { TitleCard } from './TitleCard.js'

export interface StageFrameProps {
  readonly model: AppModel
}

/** The beats that frame a story with a card in the middle of the stage. */
export const FRAMES = new Set(['title', 'credits'])

/** The title card or the credits on the stage, over a scrim, with the camera wide behind them. */
export const StageFrame = ({ model }: StageFrameProps): ReactElement | null => {
  const { spot, reel, story } = model
  if (spot === undefined || reel === undefined || !FRAMES.has(spot.kind)) return null
  const play = (): void => {
    story.toggle()
  }
  return (
    <>
      <div className="stage-scrim" aria-hidden="true" data-scrim="yes" />
      <div className="stage-card stage-frame" data-stage-card={spot.kind}>
        {spot.kind === 'title' ? (
          <TitleCard frame={reel.frame} waiting={story.waiting === true} onPlay={play} />
        ) : (
          <CreditsCard frame={reel.frame} onAgain={story.restart} />
        )}
      </div>
    </>
  )
}
