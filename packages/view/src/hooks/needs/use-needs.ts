import { useEffect, useState } from 'react'

import { boundTo, type Shown } from '../../state/needs/need-loaded.js'
import { nextItem, type NeedItem } from '../../state/needs/needs-items.js'
import type { ViewState } from '../../state/view-state.js'
import type { Actions, Answering } from '../use-actions.js'

/** Where the selected question stands: open, answered by this person, or closed before their answer landed. */
type NeedDone = 'answered' | 'gone' | undefined

/** What the person said to an approval on this page, kept for the outcome when the run state does not hold it. */
type Said = Answering['decision'] | undefined

/** The question this person answered here, and what they said to it. */
interface Sent {
  readonly key: string
  readonly said: Said
}

export interface NeedsModel {
  readonly selected: NeedItem | undefined
  /** Whether the shared model shows the selected question's run with its card's data, so an answer lands on it. */
  readonly bound: boolean
  readonly done: NeedDone
  /** The decision this person sent to the selected approval, if any. */
  readonly said: Said
  /** The shared actions, refusing any answer while the shown run is not the selected question's. */
  readonly actions: Actions
  readonly pick: (need: NeedItem) => void
  readonly next: () => void
}

/** The run row a question selects on the shared model. */
const rowFor = (need: NeedItem, runs: ViewState['runs']): Parameters<Actions['select']>[0] => {
  const row = runs.find(({ id }) => id === need.runId)
  return {
    id: need.runId,
    state: row?.state ?? 'waiting',
    pendingApprovals: row?.pendingApprovals ?? 1,
  }
}

/** The shared actions with every answer bound to the question the person sees; another run's answer is never sent. */
const boundActions = (
  actions: Actions,
  runId: string | undefined,
  sent: (said?: Said) => void,
): Actions => {
  const only =
    <A extends unknown[]>(act: (...args: A) => Promise<void>) =>
    async (...args: A): Promise<void> => {
      if (runId === undefined) return
      await act(...args)
      sent()
    }
  return {
    ...actions,
    answer: async (answering) => {
      if (runId === undefined) return
      await actions.answer(answering)
      sent(answering.decision)
    },
    settle: only(actions.settle),
    budget: only(actions.budget),
  }
}

/**
 * The Needs you page's choice: which question is selected and whether its answer landed. Picking a question selects
 * its run on the one shared model, so the cards, step-up and reconfirm stay the Living view's own.
 */
export function useNeeds(
  items: readonly NeedItem[],
  state: Shown & Pick<ViewState, 'runs'>,
  actions: Actions,
): NeedsModel {
  const [chosen, setChosen] = useState<NeedItem | undefined>(undefined)
  const [sent, setSent] = useState<Sent | undefined>(undefined)
  const opening = chosen === undefined ? items[0] : undefined
  const selected = chosen ?? opening
  const bound = boundTo(selected, state)
  const open = items.some((need) => need.key === chosen?.key)
  const { select } = actions
  const { runId, runs } = state
  const pick = (need: NeedItem): void => {
    setChosen(need)
    setSent(undefined)
    void select(rowFor(need, runs))
  }
  useEffect(() => {
    if (opening !== undefined && opening.runId !== runId) void select(rowFor(opening, runs))
  }, [opening, runId, runs, select])
  return {
    selected,
    bound,
    done: chosen === undefined || open ? undefined : sent?.key === chosen.key ? 'answered' : 'gone',
    said: sent?.said,
    actions: boundActions(actions, bound ? selected?.runId : undefined, (said) => {
      setChosen(selected)
      setSent(selected === undefined ? undefined : { key: selected.key, said })
    }),
    pick,
    next: () => {
      const after = nextItem(items, chosen?.key)
      if (after === undefined) setChosen(undefined)
      else pick(after)
    },
  }
}
