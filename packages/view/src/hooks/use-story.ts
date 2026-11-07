import { useCallback, useEffect, useRef, useState, type Dispatch } from 'react'

import type { Clock } from '../data/clock.js'
import { drawnPlan, type ViewAction } from '../state/reduce-view.js'
import type { ViewState } from '../state/view-state.js'
import { NOTHING, replayRun, untaken, type Reel, type Shown } from './story/telling.js'

export type { Reel, Shown } from './story/telling.js'

export interface StoryModel extends Shown {
  /** Pauses or plays the story; false once the story has ended, so the key is not taken. */
  readonly toggle: () => boolean
  readonly restart: () => void
  readonly reel: Reel | undefined
}

/** The replay of a finished run, beat by beat, with the current beat's caption held here. */
export function useStory(
  state: ViewState,
  clock: Clock,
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
    if (runId === undefined || !replay) return undefined
    const onToggle = (next: () => boolean): void => {
      toggled.current = next
    }
    const telling = { runId, clock, dispatch, plan: () => plan.current, onShown: setShown }
    return replayRun({ ...telling, onToggle, onReel: setReel })
  }, [runId, replay, runPlan, round, clock, dispatch])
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
