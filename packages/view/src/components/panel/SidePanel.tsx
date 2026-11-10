import type { Dispatch, ReactElement } from 'react'
import type { Plan } from '@baori/contract'

import type { Clock } from '../../data/clock.js'
import { OUTPUT } from '../../diagram/plan-graph.js'
import { findStep } from '../../diagram/plan-steps.js'
import { titleOf } from '../../diagram/words.js'
import type { Actions } from '../../hooks/use-actions.js'
import type { ViewAction } from '../../state/reduce-view.js'
import type { ViewState } from '../../state/view-state.js'
import { ApprovalPart } from './ApprovalPart.js'
import { BudgetPart } from './BudgetPart.js'
import { OutputDetail } from './detail/OutputDetail.js'
import { StepDetail } from './detail/StepDetail.js'
import { ParkedPart } from './ParkedPart.js'

export interface SidePanelProps {
  readonly state: ViewState
  readonly path: string
  readonly plan?: Plan | undefined
  readonly actions: Actions
  readonly clock: Clock
  readonly dispatch: Dispatch<ViewAction>
}

export const SidePanel = (props: SidePanelProps): ReactElement => {
  const { state, path, plan, dispatch } = props
  const step = plan === undefined ? undefined : findStep(plan.steps, path)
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
      <ApprovalPart panel={props} />
      <ParkedPart panel={props} />
      <BudgetPart panel={props} />
      {path === OUTPUT ? (
        <OutputDetail run={state.run} />
      ) : (
        <StepDetail plain={state.explain} step={step} state={state.run.steps[path]} />
      )}
    </aside>
  )
}
