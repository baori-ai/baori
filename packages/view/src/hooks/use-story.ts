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
  /** Plays the story again from its title at once, the same run kept, focus on its row. */
  readonly restart: () => void
  readonly reel: Reel | undefined
}

/** The replay of a finished run, beat by beat, with the current beat's caption held here. */
/** A live run is a story only on fakes, where its captions may show the values they read. */
export const toldLive = (state: ViewState): boolean =>
  state.runId !== undefined && !state.replay && state.mode === 'fakes'

type Toggle = () => boolean

/** Takes each story's toggle; a story begun by Watch again is played once, as soon as it can be. */
const takerOf = (playNow: boolean, take: (next: Toggle) => void): ((next: Toggle) => void) => {
  let pending = playNow
  return (next) => {
    take(next)
    if (pending && next !== untaken) pending = !next()
  }
}

/** The replay of the same run from its start: it plays at once, and focus goes to its row. */
const useRestart = (
  { runId, runPlan }: ViewState,
  dispatch: Dispatch<ViewAction>,
  again: () => void,
): (() => void) =>
  useCallback(() => {
    if (runId === undefined) return
    dispatch({ type: 'deselect' })
    dispatch({
      type: 'select',
      runId,
      replay: true,
      ...(runPlan === undefined ? {} : { plan: runPlan }),
    })
    again()
    document.querySelector<HTMLElement>(`[data-run="${CSS.escape(runId)}"]`)?.focus()
  }, [runId, runPlan, dispatch, again])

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
  const again = useRef(false)
  const { runId, replay, runPlan } = state
  useEffect(() => {
    if (runId === undefined || (!replay && !live)) return undefined
    const onToggle = takerOf(again.current, (next) => {
      toggled.current = next
    })
    again.current = false
    const telling = { runId, clock, dispatch, plan: () => plan.current, onShown: setShown }
    const told = { ...telling, onToggle, onReel: setReel, refresh: () => void refresh() }
    return replay ? replayRun(told) : liveRun(told)
  }, [runId, replay, live, runPlan, round, clock, dispatch, refresh])
  const playAgain = useCallback(() => {
    again.current = true
    setRound((count) => count + 1)
  }, [])
  const restart = useRestart(state, dispatch, playAgain)
  const toggleStory = (): boolean => toggled.current()
  return { ...shown, reel, toggle: toggleStory, restart }
}
