import { useEffect, useMemo, useReducer, useRef, type Dispatch } from 'react'

import type { Plan } from '@baori/contract'

import { guardApi } from '../data/api.js'
import { realClock } from '../data/clock.js'
import { sentencesOf, type Sentences } from '../diagram/explain.js'
import { agentPaths } from '../diagram/journey/journey-graph.js'
import type { Spot } from '../diagram/journey/spot.js'
import type { PlanGraph } from '../diagram/plan-graph.js'
import { planGraph } from '../diagram/plan-picture.js'
import { drawnPlan, reduceView, type ViewAction } from '../state/reduce-view.js'
import { liveCardRun } from '../state/replay.js'
import { railRows, type RailRow } from '../state/run-rows.js'
import { emptyView, type ViewState } from '../state/view-state.js'
import { useActions, type Actions } from './use-actions.js'
import { useGuard } from './use-guard.js'
import { useKey } from './use-key.js'
import { useKeys, type SpaceKeys } from './use-keys.js'
import { useRun } from './use-run.js'
import { useTechnical, type Technical } from './story/use-technical.js'
import { toldLive, useStory, type Reel, type StoryModel } from './use-story.js'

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
  readonly caption: string
  readonly spot: Spot | undefined
  readonly reel: Reel | undefined
  readonly story: StoryModel
  readonly technical: Technical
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

/** Choosing the run in play again: a replay starts over, a live story carries on as it is. */
const withRestart = (actions: Actions, state: ViewState, story: StoryModel): Actions => ({
  ...actions,
  select: (row) => {
    if (row.id !== state.runId) return actions.select(row)
    if (state.replay) story.restart()
    return state.replay || story.reel !== undefined ? Promise.resolve() : actions.select(row)
  },
})

/** Space pauses a story in play; once the story has ended it plays, as it did before stories. */
const spaceOf = (replay: boolean, story: StoryModel, play: () => void): SpaceKeys => ({
  play: () => {
    if (!replay || !story.toggle()) play()
  },
  toggle: () => replay && story.toggle(),
})

const useGraph = (
  plan: Plan | undefined,
  open: readonly string[],
  story: boolean,
): PlanGraph | undefined => {
  const expanded = useMemo(
    () => new Set(story && plan !== undefined ? agentPaths(plan.steps) : open),
    [open, story, plan],
  )
  return useMemo(
    () => (plan === undefined ? undefined : planGraph(plan, expanded)),
    [plan, expanded],
  )
}

const useRows = ({ runs, approvals, parked }: ViewState): readonly RailRow[] =>
  useMemo(() => railRows(runs, approvals, parked), [runs, approvals, parked])

const useSentences = (explain: boolean, plan: Plan | undefined): Sentences | undefined =>
  useMemo(() => (explain && plan !== undefined ? sentencesOf(plan) : undefined), [explain, plan])

/** The run as told: a live stream, or a story for a replay and for a live run on fakes. */
const useTold = (
  state: ViewState,
  refresh: () => Promise<void>,
  dispatch: Dispatch<ViewAction>,
): { readonly technical: Technical; readonly story: StoryModel } => {
  const technical = useTechnical()
  const live = toldLive(state) && !technical.on
  const { runId, replay } = state
  useRun(
    { replay: replay || live, ...(runId === undefined ? {} : { runId }) },
    { clock: realClock, refresh },
    dispatch,
  )
  return { technical, story: useStory(state, { clock: realClock, refresh, live }, dispatch) }
}

export function useApp(): AppModel {
  const [state, dispatch] = useReducer(reduceView, emptyView)
  const refresh = useGuard(api, realClock, dispatch)
  const { runId, replay } = state
  const { technical, story } = useTold(state, refresh, dispatch)
  const actions = withRestart(useActions(state, { api, refresh, dispatch }), state, story)
  const play = (): void => {
    void actions.play()
  }
  useKeys(state.panel, spaceOf(replay, story, play), dispatch)
  const plan = drawnPlan(state)
  const graph = useGraph(plan, state.expanded, story.spot !== undefined && !technical.on)
  const rows = useRows(state)
  useResume(rows, runId, actions.select)
  const sentences = useSentences(state.explain, plan)
  const key = useKey(refresh)
  return {
    state,
    dispatch,
    actions,
    plan,
    graph,
    rows,
    play,
    sentences,
    key,
    caption: story.caption,
    spot: story.spot,
    reel: story.reel,
    story,
    technical,
  }
}
