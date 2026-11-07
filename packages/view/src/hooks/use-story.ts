import { useCallback, useEffect, useRef, useState, type Dispatch } from 'react'

import type { Clock } from '../data/clock.js'
import { drawnPlan, type ViewAction } from '../state/reduce-view.js'
import type { ViewState } from '../state/view-state.js'
import { liveRun } from './story/live-telling.js'
import { NOTHING, replayRun, untaken, type Reel, type Shown } from './story/telling.js'

export type { Reel, Shown } from './story/telling.js'

export interface StoryModel extends Shown {
  /** Pauses or plays the story; false once the story has ended, so the key is not taken. */
  readonly toggle: () => boolean
  readonly restart: () => void
  readonly reel: Reel | undefined
}

/** The replay of a finished run, beat by beat, with the current beat's caption held here. */
/** A live run is a story only on fakes, where its captions may show the values they read. */
export const toldLive = (state: ViewState): boolean =>
  state.runId !== undefined && !state.replay && state.mode === 'fakes'

export function useStory(
  state: ViewState,
  {
    clock,
    refresh,
    live,
  }: { readonly clock: Clock; readonly refresh: () => Promise<void>; readonly live: boolean },
  dispatch: Dispatch<ViewAction>,
): StoryModel {
  const [shown, setShown] = useState<Shown>(NOTHING)
  const [reel, setReel] = useState<Reel | undefined>(undefined)
  const [round, setRound] = useState(0)
  const plan = useRef(drawnPlan(state))
  plan.current = drawnPlan(state)
  const toggled = useRef(untaken)
  const { runId, replay, runPlan } = state
  useEffect(() => {
    if (runId === undefined || (!replay && !live)) return undefined
    const onToggle = (next: () => boolean): void => {
      toggled.current = next
    }
    const telling = { runId, clock, dispatch, plan: () => plan.current, onShown: setShown }
    const told = { ...telling, onToggle, onReel: setReel, refresh: () => void refresh() }
    return replay ? replayRun(told) : liveRun(told)
  }, [runId, replay, live, runPlan, round, clock, dispatch, refresh])
  const restart = useCallback(() => {
    if (runId === undefined) return
    dispatch({ type: 'deselect' })
    dispatch({
      type: 'select',
      runId,
      replay: true,
      ...(runPlan === undefined ? {} : { plan: runPlan }),
    })
    setRound((count) => count + 1)
  }, [runId, runPlan, dispatch])
  const toggleStory = (): boolean => toggled.current()
  return { ...shown, reel, toggle: toggleStory, restart }
}
