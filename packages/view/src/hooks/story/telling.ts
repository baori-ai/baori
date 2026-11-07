import type { Dispatch } from 'react'
import type { Event, Plan } from '@baori/contract'

import type { Clock } from '../../data/clock.js'
import { readStored } from '../../data/sse.js'
import type { Spot } from '../../diagram/journey/spot.js'
import type { ViewAction } from '../../state/reduce-view.js'
import {
  beatAt,
  landedAt,
  nextChangeAt,
  settle,
  startClock,
  timeAt,
  toggle,
  type StoryClock,
} from '../../state/story/story-clock.js'
import { buildStory, type Story, type StoryBeat } from '../../state/story/story.js'
import { PACES, totalOf } from '../../state/story/timing.js'

/** What a story shows now: the current beat's caption and the step the camera frames. */
export interface Shown {
  readonly caption: string
  readonly spot?: Spot
}

/** The story as a moving picture reads it: its timed beats and the story clock's t now. */
export interface Reel {
  readonly beats: readonly StoryBeat[]
  readonly now: () => number
  readonly completed: boolean
  readonly reduced: boolean
}

export interface Telling {
  readonly runId: string
  readonly clock: Clock
  readonly dispatch: Dispatch<ViewAction>
  readonly plan: () => Plan | undefined
  readonly onShown: (shown: Shown) => void
  readonly onToggle: (toggle: () => boolean) => void
  readonly onReel: (reel: Reel | undefined) => void
}

export const NOTHING: Shown = { caption: '' }

const idle = (): void => undefined
export const untaken = (): boolean => false

const urlOf = (runId: string): string => `/api/runs/${encodeURIComponent(runId)}/events`

const reducedMotion = (): boolean =>
  typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches

const dispatchAll = (telling: Telling, events: readonly Event[]): void => {
  for (const event of events) telling.dispatch({ type: 'event', event })
}

const shownAt = (story: Story, t: number): Shown => {
  const beat = story.beats[beatAt(story.beats, t)]
  if (beat === undefined) return NOTHING
  return { caption: beat.caption, spot: { kind: beat.kind, focus: beat.focus } }
}

/** Plays one stored run as a story on the clock seam: one timer at a time, each event once. */
const tell = (telling: Telling, story: Story, reduced: boolean): (() => void) => {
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
    telling.onShown(shownAt(story, t))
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
  const now = (): number => timeAt(settle(held, clock.now()), clock.now())
  telling.onReel({ beats: story.beats, now, completed: story.completed, reduced })
  wake()
  return () => {
    cancel()
  }
}

/** Reads a finished run's events and tells them as a story; the returned function leaves it. */
export const replayRun = (telling: Telling): (() => void) => {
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
      const reduced = reducedMotion()
      stop = tell(telling, buildStory(plan, events, { pace: PACES.normal, reduced }), reduced)
    })
    .catch((error: unknown) => {
      if (!left) telling.dispatch({ type: 'notice', sentence: (error as Error).message })
    })
  return () => {
    left = true
    stop()
    telling.onToggle(untaken)
    telling.onShown(NOTHING)
    telling.onReel(undefined)
  }
}
