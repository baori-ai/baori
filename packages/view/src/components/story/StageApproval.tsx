import type { ReactElement, ReactNode } from 'react'

import { realClock } from '../../data/clock.js'
import { findStep } from '../../diagram/plan-steps.js'
import type { AppModel } from '../../hooks/use-app.js'
import { beatAt } from '../../state/story/story-clock.js'
import { ApprovalPart } from '../panel/ApprovalPart.js'
import { CardStamp } from './CardStamp.js'
import { ReplayCard } from './ReplayCard.js'

export interface StageApprovalProps {
  readonly model: AppModel
}

/** The beats a person's decision is on the stage for. */
export const ON_STAGE = new Set(['decision', 'answer', 'expired'])

const cardOf = (model: AppModel, path: string, index: number): ReactNode => {
  const { state, plan, actions, dispatch, reel } = model
  if (!state.replay) {
    return <ApprovalPart panel={{ state, path, plan, actions, clock: realClock, dispatch }} />
  }
  if (reel === undefined) return null
  const step = plan === undefined ? undefined : findStep(plan.steps, path)
  const deciding = reel.beats[index]?.kind === 'decision'
  const approval = state.run.approvals[path]
  return (
    <ReplayCard approval={approval} step={step} reel={reel} index={index} deciding={deciding} />
  )
}

export const StageApproval = ({ model }: StageApprovalProps): ReactElement | null => {
  const { spot, reel } = model
  if (spot === undefined || reel === undefined || !ON_STAGE.has(spot.kind)) return null
  const index = beatAt(reel.beats, reel.now())
  const stamp = spot.kind === 'decision' ? undefined : reel.beats[index]?.stamps.at(-1)?.text
  return (
    <>
      <div className="stage-scrim" aria-hidden="true" />
      <div className="stage-card" data-stage-card={spot.kind}>
        {cardOf(model, spot.focus, index)}
        {stamp === undefined ? null : <CardStamp key={`${String(index)}-${stamp}`} text={stamp} />}
      </div>
    </>
  )
}
