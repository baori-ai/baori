import type { Plan, Step } from '@baori/contract'
import type { Dispatch, ReactElement } from 'react'

import type { Clock } from '../../data/clock.js'
import { OUTPUT } from '../../diagram/plan-graph.js'
import { findStep } from '../../diagram/plan-steps.js'
import { conditionOf, titleOf } from '../../diagram/words.js'
import type { Actions } from '../../hooks/use-actions.js'
import type { ViewAction } from '../../state/reduce-view.js'
import type { ViewState } from '../../state/view-state.js'
import { defined } from '../defined.js'
import { AnsweredCard } from './AnsweredCard.js'
import { ApprovalCard } from './ApprovalCard.js'
import { Fact } from './Fact.js'
import { ParkedCard } from './ParkedCard.js'
import { Payload } from './Payload.js'
import { StepDetail } from './StepDetail.js'

export interface SidePanelProps {
  readonly state: ViewState
  readonly path: string
  readonly plan?: Plan
  readonly actions: Actions
  readonly clock: Clock
  readonly dispatch: Dispatch<ViewAction>
}

const OutputDetail = ({ state }: { readonly state: ViewState }): ReactElement =>
  state.run.hasOutput ? (
    <Payload label="Output" value={state.run.output} />
  ) : (
    <Fact label="Output" value="This run has no output yet." />
  )

const boundTitle = (step: Step | undefined, plan: Plan | undefined): string | undefined => {
  if (step?.kind !== 'approval' || step.binds === undefined || plan === undefined) return undefined
  const bound = findStep(plan.steps, step.binds)
  return bound === undefined ? undefined : titleOf(bound)
}

const ApprovalPart = (props: SidePanelProps): ReactElement | null => {
  const { state, path, plan, actions, clock } = props
  const approval = state.run.approvals[path]
  if (approval === undefined) return null
  const step = plan === undefined ? undefined : findStep(plan.steps, path)
  const condition = step === undefined ? undefined : conditionOf(step)
  const part = condition === undefined ? {} : { condition }
  if (approval.status !== 'pending' || state.replay)
    return <AnsweredCard approval={approval} {...part} />
  const pending = state.approvals.find(({ id }) => id === approval.id)
  const willChange = boundTitle(step, plan)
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
      {...part}
      {...defined('willChange', willChange)}
      {...defined('pending', pending)}
      {...defined('refused', state.answerRefused)}
    />
  )
}

const ParkedPart = ({ state, path, actions }: SidePanelProps): ReactElement | null => {
  const parked = state.parked.find(({ runId, step }) => runId === state.runId && step === path)
  if (parked === undefined || state.replay) return null
  return (
    <ParkedCard
      parked={parked}
      {...defined('refused', state.settleRefused)}
      onSettle={(happened) => {
        void actions.settle({ runId: parked.runId, operationId: parked.operationId, happened })
      }}
    />
  )
}

export const SidePanel = (props: SidePanelProps): ReactElement => {
  const { state, path, plan, dispatch } = props
  const step = plan === undefined ? undefined : findStep(plan.steps, path)
  const stepState = state.run.steps[path]
  const heading = path === OUTPUT ? 'Output' : step === undefined ? path : titleOf(step)
  return (
    <aside className="panel" aria-label="Step detail">
      <div className="panel-head">
        <h2 className="panel-title">{heading}</h2>
        <button
          type="button"
          className="panel-close"
          onClick={() => {
            dispatch({ type: 'panel' })
          }}
        >
          Close
        </button>
      </div>
      <ApprovalPart {...props} />
      <ParkedPart {...props} />
      {path === OUTPUT ? (
        <OutputDetail state={state} />
      ) : (
        <StepDetail
          {...(step === undefined ? {} : { step })}
          {...(stepState === undefined ? {} : { state: stepState })}
        />
      )}
    </aside>
  )
}
