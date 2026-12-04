import { beatAt, type Speed, type StoryClock } from '../../state/story/story-clock.js'
import type { Story } from '../../state/story/story.js'
import { NOTHING, type Reel, type Shown } from './telling-types.js'

export interface Told {
  readonly reduced: boolean
  /** Each beat lasts as long as it really took. */
  readonly real: boolean
  /** A replay waits paused on its title until it is played; a live story plays through. */
  readonly waits: boolean
  readonly speed: Speed
}

export const idle = (): void => undefined

/** The current beat's caption and spot, whether the clock plays, its speed and the beat's index. */
export const shownAt = (story: Story, t: number, clock: StoryClock): Shown => {
  const index = beatAt(story.beats, t)
  const beat = story.beats[index]
  if (beat === undefined) return NOTHING
  const { playing, speed } = clock
  const spot = { kind: beat.kind, focus: beat.focus }
  const shown = { caption: beat.caption, spot, playing, speed, index }
  return beat.kind === 'title' && !playing ? { ...shown, waiting: true } : shown
}

/** The story as a moving picture reads it, with the story clock's t behind now. */
export const reelOf = (
  story: Story,
  now: () => number,
  motion: { readonly reduced: boolean; readonly real: boolean; readonly runId: string },
): Reel => {
  const { beats, completed, receipt, ticket, frame } = story
  const reel = { beats, now, completed, receipt, ticket, frame, ...motion }
  return story.took === undefined ? reel : { ...reel, took: story.took }
}
