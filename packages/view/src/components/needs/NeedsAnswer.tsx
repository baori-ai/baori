import { useEffect, useRef, type ReactElement } from 'react'

import { realClock } from '../../data/clock.js'
import type { NeedsModel } from '../../hooks/needs/use-needs.js'
import type { AppModel } from '../../hooks/use-app.js'
import { withNeed } from '../../state/needs/need-loaded.js'
import { eyebrowOf, YES_WORDS, type NeedItem } from '../../state/needs/needs-items.js'
import { ApprovalPart } from '../panel/ApprovalPart.js'
import { BudgetPart } from '../panel/BudgetPart.js'
import { ParkedPart } from '../panel/ParkedPart.js'
import type { SidePanelProps } from '../panel/SidePanel.js'

export interface NeedsAnswerProps {
  readonly need: NeedItem
  readonly needs: NeedsModel
  readonly model: AppModel
}

/** The step a question stands on: its own, or for a budget park the step the run's events name. */
const pathOf = (need: NeedItem, model: AppModel): string =>
  need.path === '' ? (model.state.run.budget?.path ?? '') : need.path

/**
 * The selected question's answer side: what it asks, what a yes does, and the run's own card with its buttons. The
 * card is the Living view's, on the shared model, so step-up and reconfirm are the one implementation. An approval the
 * run state has not reached yet is read from the polled list, so the card never waits on the story.
 */
export const NeedsAnswer = ({ need, needs, model }: NeedsAnswerProps): ReactElement => {
  const heading = useRef<HTMLHeadingElement>(null)
  useEffect(() => {
    heading.current?.focus()
  }, [need.key])
  const panel: SidePanelProps = {
    state: withNeed(model.state, need),
    path: pathOf(need, model),
    plan: model.plan,
    actions: needs.actions,
    clock: realClock,
    dispatch: model.dispatch,
  }
  return (
    <section
      className="needs-answer"
      aria-labelledby="needs-question"
      data-needs-answer={need.kind}
    >
      <p className="eyebrow">{eyebrowOf(need)}</p>
      <h2 id="needs-question" ref={heading} tabIndex={-1}>
        {need.title}
      </h2>
      <p className="needs-yes">{YES_WORDS[need.kind]}</p>
      {needs.bound ? (
        <div className="needs-card">
          <ApprovalPart panel={panel} />
          <ParkedPart panel={panel} />
          <BudgetPart panel={panel} />
          {need.kind === 'version' ? <p data-need-why="yes">{model.state.run.sentence}</p> : null}
        </div>
      ) : (
        <p className="needs-loading" role="status">
          Loading this question.
        </p>
      )}
    </section>
  )
}
