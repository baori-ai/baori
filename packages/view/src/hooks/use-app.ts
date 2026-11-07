import { useEffect, useMemo, useReducer, useRef, type Dispatch } from 'react'

import type { Plan } from '@baori/contract'

import { guardApi } from '../data/api.js'
import { realClock } from '../data/clock.js'
import { sentencesOf, type Sentences } from '../diagram/explain.js'
import type { PlanGraph } from '../diagram/plan-graph.js'
import { planGraph } from '../diagram/plan-picture.js'
import { drawnPlan, reduceView, type ViewAction } from '../state/reduce-view.js'
import { liveCardRun } from '../state/replay.js'
import { railRows, type RailRow } from '../state/run-rows.js'
import { emptyView, type ViewState } from '../state/view-state.js'
import { useActions, type Actions } from './use-actions.js'
import { useGuard } from './use-guard.js'
import { useKey } from './use-key.js'
import { useKeys } from './use-keys.js'
import { useRun } from './use-run.js'

const api = guardApi()

export interface AppModel {
  readonly state: ViewState
  readonly dispatch: Dispatch<ViewAction>
  readonly actions: Actions
  readonly plan: Plan | undefined
  readonly graph: PlanGraph | undefined
  readonly rows: readonly RailRow[]
  readonly play: () => void
  readonly sentences: Sentences | undefined
  readonly key: ReturnType<typeof useKey>
}

/** On page load a run that is still live opens by itself, so a reload rebuilds the same screen. */
const useResume = (
  rows: readonly RailRow[],
  runId: string | undefined,
  select: Actions['select'],
): void => {
  const resumed = useRef(false)
  useEffect(() => {
    if (resumed.current || rows.length === 0) return
    resumed.current = true
    const live = rows.find((row) => liveCardRun(row.state, row.pendingApprovals))
    if (live !== undefined && runId === undefined) void select(live)
  }, [rows, runId, select])
}

export function useApp(): AppModel {
  const [state, dispatch] = useReducer(reduceView, emptyView)
  const refresh = useGuard(api, realClock, dispatch)
  const { runId, replay } = state
  useRun(
    { replay, ...(runId === undefined ? {} : { runId }) },
    { clock: realClock, refresh },
    dispatch,
  )
  const actions = useActions(state, { api, refresh, dispatch })
  const play = (): void => {
    void actions.play()
  }
  useKeys(state.panel, play, dispatch)
  const plan = drawnPlan(state)
  const expanded = useMemo(() => new Set(state.expanded), [state.expanded])
  const graph = useMemo(
    () => (plan === undefined ? undefined : planGraph(plan, expanded)),
    [plan, expanded],
  )
  const rows = useMemo(
    () => railRows(state.runs, state.approvals, state.parked),
    [state.runs, state.approvals, state.parked],
  )
  useResume(rows, runId, actions.select)
  const sentences = useMemo(
    () => (state.explain && plan !== undefined ? sentencesOf(plan) : undefined),
    [state.explain, plan],
  )
  const key = useKey(refresh)
  return { state, dispatch, actions, plan, graph, rows, play, sentences, key }
}
