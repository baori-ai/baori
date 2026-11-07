import type { Event, Plan } from '@baori/contract'

import { reduceAll } from '../reduce-run.js'
import type { Beat } from './beat-kind.js'
import { buildBeats, ordered } from './beats.js'
import { captionOf } from './captions.js'
import { withChapters, type Chapter } from './chapters.js'
import { stampsOf } from './stamps/stamps.js'
import type { Stamp } from './stamps/stamp-words.js'
import { timeBeats, timeBeatsReal, type Timing, type TimingOptions } from './timing.js'

export interface StoryBeat extends Beat, Timing {
  readonly chapter: Chapter
  readonly caption: string
  readonly stamps: readonly Stamp[]
}

export interface Story {
  readonly events: readonly Event[]
  readonly beats: readonly StoryBeat[]
  readonly completed: boolean
}

/** A plan and one run's events as a story: beats with their chapter, caption and timing. */
export const buildStory = (plan: Plan, events: readonly Event[], options: TimingOptions): Story => {
  const sorted = ordered(events)
  const chaptered = withChapters(plan, buildBeats(plan, sorted))
  const beats =
    options.real === true
      ? timeBeatsReal(
          chaptered,
          sorted.map(({ timestamp }) => timestamp),
          options,
        )
      : timeBeats(chaptered, options)
  return {
    events: sorted,
    completed: sorted.some(
      (event) =>
        event.type === 'RUN_FINISHED' && (event as { outcome?: string }).outcome === 'completed',
    ),
    beats: beats.map((beat) => {
      const context = { plan, events: sorted, run: reduceAll(sorted.slice(0, beat.to)) }
      return { ...beat, caption: captionOf(context, beat), stamps: stampsOf(context, beat) }
    }),
  }
}
