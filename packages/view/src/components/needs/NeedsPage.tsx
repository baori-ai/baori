import type { ReactElement } from 'react'

import { useNeeds } from '../../hooks/needs/use-needs.js'
import type { AppModel } from '../../hooks/use-app.js'
import { GONE, nextItem, outcomeOf, type NeedItem } from '../../state/needs/needs-items.js'
import { NeedsAnswer } from './NeedsAnswer.js'
import { NeedsEmpty } from './NeedsEmpty.js'
import { NeedsList } from './NeedsList.js'
import { NeedsOutcome } from './NeedsOutcome.js'

export interface NeedsPageProps {
  readonly model: AppModel
  readonly items: readonly NeedItem[]
}

/** Needs you: every question agents wait on, and the selected one's answer, or Bao napping when none waits. */
export const NeedsPage = ({ model, items }: NeedsPageProps): ReactElement => {
  const needs = useNeeds(items, model.state, model.actions)
  const { selected, done } = needs
  const status =
    selected === undefined ? undefined : model.state.run.approvals[selected.path]?.status
  const onNext = nextItem(items, selected?.key) === undefined ? undefined : needs.next
  return (
    <main className="page needs" data-page="needs">
      <header className="page-head">
        <h1 tabIndex={-1} data-page-title="needs">
          Needs you
        </h1>
        <p className="lede">
          Answer what your agents wait on: pick a question, read it, say yes or no.
        </p>
      </header>
      <div className="needs-grid">
        {items.length === 0 ? (
          <NeedsEmpty />
        ) : (
          <NeedsList items={items} selected={selected?.key} onPick={needs.pick} />
        )}
        {selected === undefined ? null : done === undefined ? (
          <NeedsAnswer need={selected} needs={needs} model={model} />
        ) : (
          <NeedsOutcome
            sentence={done === 'gone' ? GONE : outcomeOf(selected.kind, status)}
            onNext={onNext}
          />
        )}
      </div>
    </main>
  )
}
