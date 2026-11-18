import type { ReactElement } from 'react'
import type { Plan, Step } from '@baori/contract'

import { boundWrite, findStep } from '../../diagram/plan-steps.js'
import { conditionOf } from '../../diagram/words.js'
import { AnsweredCard } from './card/AnsweredCard.js'
import { ApprovalCard } from './card/ApprovalCard.js'
import { stoppedSentence } from '../../state/selectors.js'
import type { SidePanelProps } from './SidePanel.js'

export interface ApprovalPartProps {
  readonly panel: SidePanelProps
}

const stepAt = (plan: Plan | undefined, path: string): Step | undefined =>
  plan === undefined ? undefined : findStep(plan.steps, path)

export const ApprovalPart = ({ panel }: ApprovalPartProps): ReactElement | null => {
  const { state, path, plan, actions, clock } = panel
  const approval = state.run.approvals[path]
  if (approval === undefined) return null
  const step = stepAt(plan, path)
  const condition = step === undefined ? undefined : conditionOf(step)
  if (approval.status !== 'pending' || state.replay) {
    const stopped = approval.status === 'expired' && !state.replay
    const ended = approval.status === 'approved' ? stoppedSentence(state.run) : undefined
    return (
      <AnsweredCard
        approval={approval}
        stoppedAnswers={stopped}
        condition={condition}
        runEnded={ended}
      />
    )
  }
  return (
    <ApprovalCard
      key={approval.id ?? path}
      approval={approval}
      answering={state.answering}
      takeFocus={state.panelFocus}
      clock={clock}
      onAnswer={(answer) => {
        void actions.answer(answer)
      }}
      onFreshRead={() => {
        void actions.freshRead()
      }}
      condition={condition}
      binds={boundWrite(plan, step, approval.binds)}
      pending={state.approvals.find(({ id }) => id === approval.id)}
      refused={state.answerRefused}
      signInAsked={state.signInAsked}
      runId={state.runId}
    />
  )
}
