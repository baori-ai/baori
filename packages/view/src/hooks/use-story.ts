import { useCallback, useEffect, useMemo, useRef, useState, type Dispatch } from 'react'

import type { Clock } from '../data/clock.js'
import { drawnPlan, type ViewAction } from '../state/reduce-view.js'
import type { ViewState } from '../state/view-state.js'
import { liveRun } from './story/live-telling.js'
import { NOTHING, replayRun, untaken, type Player, type Reel, type Shown } from './story/telling.js'
import { playerModel, usePlayerSettings, type PlayerModel } from './story/use-player-settings.js'

export type { Reel, Shown } from './story/telling.js'
export type { PlayerModel } from './story/use-player-settings.js'

export interface StoryModel extends Shown {
  /** Pauses or plays the story; false once the story has ended, so the key is not taken. */
  readonly toggle: () => boolean
  /** Plays the story again from its title at once, the same run kept, focus on its row. */
  readonly restart: () => void
  readonly reel: Reel | undefined
  /** A replay's controls; a live story has none. */
  readonly player: PlayerModel | undefined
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

/** A value read from inside an effect without restarting it. */
const useLatest = <T>(value: T): { readonly current: T } => {
  const held = useRef(value)
  held.current = value
  return held
}

/** What a telling hands back: the beat shown, the reel and, for a replay, the player. */
const useSeen = () => {
  const [shown, onShown] = useState<Shown>(NOTHING)
  const [reel, onReel] = useState<Reel | undefined>(undefined)
  const [player, onPlayer] = useState<Player | undefined>(undefined)
  const seen = useMemo(() => ({ onShown, onReel, onPlayer }), [onShown, onReel, onPlayer])
  return { shown, reel, player, seen }
}

/** Watch again: a new round of the same story, played as soon as it can be. */
const useAgain = (state: ViewState, dispatch: Dispatch<ViewAction>) => {
  const [round, setRound] = useState(0)
  const again = useRef(false)
  const playAgain = useCallback(() => {
    again.current = true
    setRound((count) => count + 1)
  }, [])
  return { round, again, restart: useRestart(state, dispatch, playAgain) }
}

export function useStory(
  state: ViewState,
  {
    clock,
    refresh,
    live,
  }: { readonly clock: Clock; readonly refresh: () => Promise<void>; readonly live: boolean },
  dispatch: Dispatch<ViewAction>,
): StoryModel {
  const { shown, reel, player, seen } = useSeen()
  const settings = usePlayerSettings()
  const held = useLatest(settings.held)
  const { round, again, restart } = useAgain(state, dispatch)
  const plan = useLatest(drawnPlan(state))
  const toggled = useRef(untaken)
  const { runId, replay, runPlan } = state
  useEffect(() => {
    if (runId === undefined || (!replay && !live)) return undefined
    const onToggle = takerOf(again.current, (next) => {
      toggled.current = next
    })
    again.current = false
    const told = {
      ...seen,
      runId,
      clock,
      dispatch,
      onToggle,
      plan: () => plan.current,
      settings: () => held.current,
      refresh: () => void refresh(),
    }
    return replay ? replayRun(told) : liveRun(told)
  }, [runId, replay, live, runPlan, round, clock, dispatch, refresh, seen, plan, held, again])
  const toggleStory = (): boolean => toggled.current()
  return { ...shown, reel, toggle: toggleStory, restart, player: playerModel(player, settings) }
}
