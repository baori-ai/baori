import type { ReactElement } from 'react'
import type { Plan, Step } from '@baori/contract'

import { boundWrite, findStep } from '../../diagram/plan-steps.js'
import { conditionOf } from '../../diagram/words.js'
import { AnsweredCard } from './card/AnsweredCard.js'
import { ApprovalCard } from './card/ApprovalCard.js'
import { stoppedSentence } from '../../state/selectors.js'
import type { ApprovalState } from '../../state/run-state.js'
import { cardWithoutShows, isLessonApproval } from '../../state/learning/lesson-evidence.js'
import { LessonEvidence } from '../learning/LessonEvidence.js'
import type { SidePanelProps } from './SidePanel.js'

export interface ApprovalPartProps {
  readonly panel: SidePanelProps
}

const stepAt = (plan: Plan | undefined, path: string): Step | undefined =>
  plan === undefined ? undefined : findStep(plan.steps, path)

const answeredCard = (
  panel: SidePanelProps,
  approval: ApprovalState,
  condition: string | undefined,
): ReactElement => (
  <AnsweredCard
    approval={approval}
    stoppedAnswers={approval.status === 'expired' && !panel.state.replay}
    condition={condition}
    runEnded={approval.status === 'approved' ? stoppedSentence(panel.state.run) : undefined}
  />
)

interface Pending {
  readonly approval: ApprovalState
  readonly step: Step | undefined
  readonly condition: string | undefined
}

const pendingCard = (
  panel: SidePanelProps,
  { approval, step, condition }: Pending,
): ReactElement => {
  const { state, plan, actions, clock } = panel
  return (
    <ApprovalCard
      key={approval.id ?? panel.path}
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

export const ApprovalPart = ({ panel }: ApprovalPartProps): ReactElement | null => {
  const approval = panel.state.run.approvals[panel.path]
  if (approval === undefined) return null
  const step = stepAt(panel.plan, panel.path)
  const condition = step === undefined ? undefined : conditionOf(step)
  const lesson = isLessonApproval(approval.approvers)
  const shown = lesson ? cardWithoutShows(approval) : approval
  const card =
    approval.status !== 'pending' || panel.state.replay
      ? answeredCard(panel, shown, condition)
      : pendingCard(panel, { approval: shown, step, condition })
  if (!lesson) return card
  return (
    <>
      <LessonEvidence shows={approval.shows} />
      {card}
    </>
  )
}
