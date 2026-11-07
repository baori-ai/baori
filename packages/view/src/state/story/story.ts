import type { Event, Plan } from '@baori/contract'

import { reduceAll } from '../reduce-run.js'
import type { Beat } from './beat-kind.js'
import { buildBeats, ordered } from './beats.js'
import { captionOf } from './captions.js'
import { withChapters, type Chapter } from './chapters.js'
import { timeBeats, type Timing, type TimingOptions } from './timing.js'

interface StoryBeat extends Beat, Timing {
  readonly chapter: Chapter
  readonly caption: string
}

export interface Story {
  readonly events: readonly Event[]
  readonly beats: readonly StoryBeat[]
}

/** A plan and one run's events as a story: beats with their chapter, caption and timing. */
export const buildStory = (plan: Plan, events: readonly Event[], options: TimingOptions): Story => {
  const sorted = ordered(events)
  const beats = timeBeats(withChapters(plan, buildBeats(plan, sorted)), options)
  return {
    events: sorted,
    beats: beats.map((beat) => ({
      ...beat,
      caption: captionOf({ plan, events: sorted, run: reduceAll(sorted.slice(0, beat.to)) }, beat),
    })),
  }
}
