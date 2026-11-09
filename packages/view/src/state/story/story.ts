import type { Event, Plan } from '@baori/contract'

import { reduceAll } from '../reduce-run.js'
import type { Beat } from './beat-kind.js'
import { buildBeats, ordered } from './beats.js'
import { nounOf } from './caption-context.js'
import { captionOf } from './captions.js'
import { withChapters, type Chapter } from './chapters.js'
import { frameOf, framed, type Frame } from './frame/frames.js'
import { stampsOf } from './stamps/stamps.js'
import type { Stamp } from './stamps/stamp-words.js'
import { receiptOf, ticketName, type Receipt } from './receipt/receipt.js'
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
  readonly receipt: Receipt
  readonly ticket: string
  readonly frame: Frame
  readonly took?: number
}

const timed = (plan: Plan, sorted: readonly Event[], options: TimingOptions) => {
  const chaptered = withChapters(plan, framed(buildBeats(plan, sorted), sorted))
  if (options.real !== true) return timeBeats(chaptered, options)
  return timeBeatsReal(
    chaptered,
    sorted.map(({ timestamp }) => timestamp),
    options,
  )
}

const completedIn = (events: readonly Event[]): boolean =>
  events.some(
    (event) =>
      event.type === 'RUN_FINISHED' && (event as { outcome?: string }).outcome === 'completed',
  )

/** A plan and one run's events as a story: beats with their chapter, caption, stamps and timing. */
export const buildStory = (plan: Plan, events: readonly Event[], options: TimingOptions): Story => {
  const sorted = ordered(events)
  const beats = timed(plan, sorted, options).map((beat) => {
    const context = { plan, events: sorted, run: reduceAll(sorted.slice(0, beat.to)) }
    return { ...beat, caption: captionOf(context, beat), stamps: stampsOf(context, beat) }
  })
  const run = reduceAll(sorted)
  const completed = completedIn(sorted)
  const receipt = receiptOf({ plan, events: sorted, beats, run, completed })
  const ticket = ticketName(run.input, nounOf(plan))
  const told = { events: sorted, completed, beats, receipt, ticket, frame: frameOf(plan) }
  return run.durationMs === undefined ? told : { ...told, took: run.durationMs }
}
