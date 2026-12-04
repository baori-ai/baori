import { useState } from 'react'

import { boundTo, nextItem, type NeedItem } from '../../state/needs/needs-items.js'
import type { ViewState } from '../../state/view-state.js'
import type { Actions } from '../use-actions.js'

/** Where the selected question stands: open, answered by this person, or closed before their answer landed. */
export type NeedDone = 'answered' | 'gone' | undefined

export interface NeedsModel {
  readonly selected: NeedItem | undefined
  /** Whether the shared model shows the selected question's run, so an answer lands on it. */
  readonly bound: boolean
  readonly done: NeedDone
  /** The shared actions, refusing any answer while the shown run is not the selected question's. */
  readonly actions: Actions
  readonly pick: (need: NeedItem) => void
  readonly next: () => void
}

/** The shared actions with every answer bound to the question the person sees; another run's answer is never sent. */
const boundActions = (actions: Actions, runId: string | undefined, sent: () => void): Actions => {
  const only =
    <A extends unknown[]>(act: (...args: A) => Promise<void>) =>
    async (...args: A): Promise<void> => {
      if (runId === undefined) return
      await act(...args)
      sent()
    }
  return {
    ...actions,
    answer: only(actions.answer),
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
  state: Pick<ViewState, 'runId' | 'runs'>,
  actions: Actions,
): NeedsModel {
  const [chosen, setChosen] = useState<NeedItem | undefined>(undefined)
  const [sent, setSent] = useState<string | undefined>(undefined)
  const bound = boundTo(chosen, state.runId)
  const open = items.some((need) => need.key === chosen?.key)
  const pick = (need: NeedItem): void => {
    setChosen(need)
    setSent(undefined)
    const row = state.runs.find(({ id }) => id === need.runId)
    void actions.select({
      id: need.runId,
      state: row?.state ?? 'waiting',
      pendingApprovals: row?.pendingApprovals ?? 1,
    })
  }
  return {
    selected: chosen,
    bound,
    done: chosen === undefined || open ? undefined : sent === chosen.key ? 'answered' : 'gone',
    actions: boundActions(actions, bound ? chosen?.runId : undefined, () => {
      setSent(chosen?.key)
    }),
    pick,
    next: () => {
      const after = nextItem(items, chosen?.key)
      if (after === undefined) setChosen(undefined)
      else pick(after)
    },
  }
}
