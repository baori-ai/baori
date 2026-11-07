import { useCallback, useEffect, useRef, useState, type Dispatch } from 'react'
import type { Event, Plan } from '@baori/contract'

import type { Clock } from '../data/clock.js'
import type { Spot } from '../diagram/journey/spot.js'
import { readStored } from '../data/sse.js'
import { drawnPlan, type ViewAction } from '../state/reduce-view.js'
import {
  beatAt,
  landedAt,
  nextChangeAt,
  settle,
  startClock,
  timeAt,
  toggle,
  type StoryClock,
} from '../state/story/story-clock.js'
import { buildStory, type Story } from '../state/story/story.js'
import { PACES, totalOf } from '../state/story/timing.js'
import type { ViewState } from '../state/view-state.js'

/** What a story shows now: the current beat's caption and the step the camera frames. */
export interface Shown {
  readonly caption: string
  readonly spot?: Spot
}

export interface StoryModel extends Shown {
  /** Pauses or plays the story; false once the story has ended, so the key is not taken. */
  readonly toggle: () => boolean
  readonly restart: () => void
}

interface Telling {
  readonly runId: string
  readonly clock: Clock
  readonly dispatch: Dispatch<ViewAction>
  readonly plan: () => Plan | undefined
  readonly onShown: (shown: Shown) => void
  readonly onToggle: (toggle: () => boolean) => void
}

const NOTHING: Shown = { caption: '' }

const idle = (): void => undefined
const untaken = (): boolean => false

const urlOf = (runId: string): string => `/api/runs/${encodeURIComponent(runId)}/events`

const reducedMotion = (): boolean =>
  typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches

const dispatchAll = (telling: Telling, events: readonly Event[]): void => {
  for (const event of events) telling.dispatch({ type: 'event', event })
}

/** Plays one stored run as a story on the clock seam: one timer at a time, each event once. */
const tell = (telling: Telling, story: Story): (() => void) => {
  const { clock } = telling
  let held: StoryClock = startClock(totalOf(story.beats), clock.now())
  let landed = 0
  let cancel = idle
  const wake = (): void => {
    held = settle(held, clock.now())
    const t = timeAt(held, clock.now())
    const reached = landedAt(story.beats, t)
    dispatchAll(telling, story.events.slice(landed, reached))
    landed = Math.max(landed, reached)
    const beat = story.beats[beatAt(story.beats, t)]
    telling.onShown(
      beat === undefined
        ? NOTHING
        : { caption: beat.caption, spot: { kind: beat.kind, focus: beat.focus } },
    )
    const next = held.playing ? nextChangeAt(story.beats, t) : undefined
    cancel = next === undefined ? idle : clock.after(Math.ceil((next - t) / held.speed), wake)
  }
  telling.onToggle(() => {
    held = settle(held, clock.now())
    if (timeAt(held, clock.now()) >= held.end) return false
    cancel()
    held = toggle(held, clock.now())
    wake()
    return true
  })
  wake()
  return () => {
    cancel()
  }
}

const replayRun = (telling: Telling): (() => void) => {
  let left = false
  let stop = idle
  void readStored({ url: urlOf(telling.runId), from: 0, clock: telling.clock })
    .then((events) => {
      const plan = telling.plan()
      if (left || events.length === 0) return
      if (plan === undefined) {
        dispatchAll(telling, events)
        return
      }
      const story = buildStory(plan, events, { pace: PACES.normal, reduced: reducedMotion() })
      stop = tell(telling, story)
    })
    .catch((error: unknown) => {
      if (!left) telling.dispatch({ type: 'notice', sentence: (error as Error).message })
    })
  return () => {
    left = true
    stop()
    telling.onToggle(untaken)
    telling.onShown(NOTHING)
  }
}

/** The replay of a finished run, beat by beat, with the current beat's caption held here. */
export function useStory(
  state: ViewState,
  clock: Clock,
  dispatch: Dispatch<ViewAction>,
): StoryModel {
  const [shown, setShown] = useState<Shown>(NOTHING)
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
    return replayRun({ ...telling, onToggle })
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
  return { ...shown, toggle: toggleStory, restart }
}
