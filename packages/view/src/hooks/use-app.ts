import { useEffect, useMemo, useReducer, useRef, type Dispatch } from 'react'

import type { Plan } from '@baori/contract'

import { guardControls } from '../data/controls-api.js'
import { guardApi } from '../data/api.js'
import { realClock } from '../data/clock.js'
import { sentencesOf, type Sentences } from '../diagram/explain.js'
import { agentPaths } from '../diagram/journey/journey-graph.js'
import type { Spot } from '../diagram/journey/spot.js'
import type { PlanGraph } from '../diagram/plan-graph.js'
import { fallbackRoom } from '../diagram/journey/fallback-room.js'
import { planGraph } from '../diagram/plan-picture.js'
import type { DraftView } from '../state/draft/draft-status.js'
import { drawnPlan, reduceView, type ViewAction } from '../state/reduce-view.js'
import { isLive } from '../state/run-state.js'
import { runAsked, runToOpen } from '../state/replay.js'
import { railRows, type RailRow } from '../state/run-rows.js'
import { emptyView, type ViewState } from '../state/view-state.js'
import { useDraftFeed } from './draft/use-draft.js'
import { useActions, type Actions } from './use-actions.js'
import { useGuard } from './use-guard.js'
import { useKey } from './use-key.js'
import { useKeys, type SpaceKeys } from './use-keys.js'
import type { Presenter } from './story/use-presenter.js'
import type { SaveStory } from './story/use-save-story.js'
import type { Technical } from './story/use-technical.js'
import { useTold } from './story/use-told.js'
import type { Reel, StoryModel } from './use-story.js'

/** The one guard API of the page. */
export const api = guardApi()

/** The controls API of the same guard. */
export const controlsApi = guardControls()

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
  readonly presenter: Presenter
  readonly save: SaveStory | undefined
  readonly draft: DraftView | undefined
}

/**
 * On page load the run the address names opens, else a live run, so a reload rebuilds the screen; a story file
 * opens its run.
 */
const useResume = (state: ViewState, rows: readonly RailRow[], select: Actions['select']): void => {
  const resumed = useRef(false)
  const { runId, mode } = state
  useEffect(() => {
    if (resumed.current || rows.length === 0) return
    resumed.current = true
    const opened = runToOpen(rows, mode, runAsked(globalThis.location.search))
    if (opened !== undefined && runId === undefined) void select(opened)
  }, [rows, runId, mode, select])
}

/** Choosing the run in play again: a replay starts over, a run still going carries on, a finished live story opens its replay. */
const withRestart = (actions: Actions, state: ViewState, story: StoryModel): Actions => ({
  ...actions,
  select: (row) => {
    if (row.id !== state.runId) return actions.select(row)
    if (state.replay) story.restart()
    return state.replay || isLive(state.run.status) ? Promise.resolve() : actions.select(row)
  },
})

/** Space pauses a story in play; once the story has ended it plays, as it did before stories. */
const spaceOf = (
  { replay, story, presenter }: { replay: boolean; story: StoryModel; presenter: Presenter },
  play: () => void,
): SpaceKeys => ({
  play: () => {
    if (!replay || !story.toggle()) play()
  },
  toggle: () => replay && story.toggle(),
  leave: presenter.leave,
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
    () =>
      plan === undefined ? undefined : planGraph(plan, expanded, story ? fallbackRoom : undefined),
    [plan, expanded, story],
  )
}

const useRows = ({ runs, approvals, parked }: ViewState): readonly RailRow[] =>
  useMemo(() => railRows(runs, approvals, parked), [runs, approvals, parked])

const useSentences = (explain: boolean, plan: Plan | undefined): Sentences | undefined =>
  useMemo(() => (explain && plan !== undefined ? sentencesOf(plan) : undefined), [explain, plan])

export function useApp(): AppModel {
  const [state, dispatch] = useReducer(reduceView, emptyView)
  const refresh = useGuard(api, realClock, dispatch)
  const { replay } = state
  const { technical, story, presenter, save } = useTold(state, refresh, dispatch)
  const actions = withRestart(useActions(state, { api, refresh, dispatch }), state, story)
  const play = (): void => {
    void actions.play()
  }
  useKeys(state.panel, spaceOf({ replay, story, presenter }, play), dispatch)
  const plan = drawnPlan(state)
  const graph = useGraph(plan, state.expanded, story.spot !== undefined && !technical.on)
  const rows = useRows(state)
  useResume(state, rows, actions.select)
  const sentences = useSentences(state.explain, plan)
  const key = useKey(refresh)
  const draft = useDraftFeed(api, realClock, plan)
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
    presenter,
    save,
    draft,
  }
}
