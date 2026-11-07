import {
  beatAt,
  extendClock,
  landedAt,
  nextChangeAt,
  settle,
  startClock,
  timeAt,
  toggle,
  type StoryClock,
} from '../../state/story/story-clock.js'
import type { Story } from '../../state/story/story.js'
import { totalOf } from '../../state/story/timing.js'
import { NOTHING, untaken, type Shown, type Telling } from './telling-types.js'

const idle = (): void => undefined

const shownAt = (story: Story, t: number): Shown => {
  const beat = story.beats[beatAt(story.beats, t)]
  if (beat === undefined) return NOTHING
  return { caption: beat.caption, spot: { kind: beat.kind, focus: beat.focus } }
}

/** One story clock on the clock seam: one timer at a time, each event landed once and in order. */
export class Narrator {
  private held: StoryClock
  private story: Story | undefined
  private landed = 0
  private count = 0
  private cancel = idle

  constructor(
    private readonly telling: Telling,
    private readonly pace: { readonly reduced: boolean; readonly real: boolean },
  ) {
    this.held = startClock(Infinity, telling.clock.now())
    telling.onToggle(() => this.toggle())
  }

  /** Tells the story as it now stands; open while more events may still come. */
  grow(story: Story, open: boolean): void {
    const total = totalOf(story.beats)
    const end = open ? Infinity : total
    const back = story.beats[this.count]?.start ?? Infinity
    this.held = extendClock(this.held, { end, back }, this.telling.clock.now())
    this.count = story.beats.length
    this.story = story
    const now = (): number => this.timeNow()
    const { beats, completed, receipt, ticket } = story
    const reel = { beats, now, completed, receipt, ticket, ...this.pace }
    this.telling.onReel(story.took === undefined ? reel : { ...reel, took: story.took })
    this.cancel()
    this.wake()
  }

  leave(): void {
    this.cancel()
    this.telling.onToggle(untaken)
    this.telling.onShown(NOTHING)
    this.telling.onReel(undefined)
  }

  private timeNow(): number {
    const now = this.telling.clock.now()
    return timeAt(settle(this.held, now), now)
  }

  private wake(): void {
    const { story, telling } = this
    if (story === undefined) return
    this.held = settle(this.held, telling.clock.now())
    const t = timeAt(this.held, telling.clock.now())
    const reached = landedAt(story.beats, t)
    for (const event of story.events.slice(this.landed, reached)) {
      telling.dispatch({ type: 'event', event })
    }
    this.landed = Math.max(this.landed, reached)
    telling.onShown(shownAt(story, t))
    const next = this.held.playing ? nextChangeAt(story.beats, t) : undefined
    const wait = next === undefined ? undefined : Math.ceil((next - t) / this.held.speed)
    this.cancel =
      wait === undefined
        ? idle
        : telling.clock.after(wait, () => {
            this.wake()
          })
  }

  private toggle(): boolean {
    const now = this.telling.clock.now()
    this.held = settle(this.held, now)
    if (timeAt(this.held, now) >= this.held.end) return false
    this.cancel()
    this.held = toggle(this.held, now)
    this.wake()
    return true
  }
}
