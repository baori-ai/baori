import type { ReactElement } from 'react'

import type { AppModel } from '../../hooks/use-app.js'
import { StageApproval } from '../story/StageApproval.js'
import { FRAMES, StageFrame } from '../story/StageFrame.js'
import { StoryHud } from '../story/StoryHud.js'
import { StoryReceipt } from '../story/StoryReceipt.js'

export interface StageOverlaysProps {
  readonly model: AppModel
}

/** What a story lays over its picture: a title or closing card, or the pace, the approval and the receipt. */
export const StageOverlays = ({ model }: StageOverlaysProps): ReactElement | null => {
  const { spot, reel, technical, state } = model
  if (technical.on || spot === undefined || reel === undefined) return null
  if (FRAMES.has(spot.kind)) return <StageFrame model={model} />
  return (
    <>
      <StoryHud reel={reel} run={state.run} speed={model.story.speed ?? 1} />
      <StageApproval model={model} />
      {spot.kind === 'finish' ? (
        <div className="stage-card stage-receipt" data-receipt-card="yes">
          <StoryReceipt receipt={reel.receipt} ticket={reel.ticket} />
        </div>
      ) : null}
    </>
  )
}
