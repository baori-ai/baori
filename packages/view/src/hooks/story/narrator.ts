import {
  extendClock,
  landedAt,
  nextChangeAt,
  seekTo,
  settle,
  startClock,
  stepBy,
  stepTo,
  timeAt,
  toggle,
  withSpeed,
  type StoryClock,
} from '../../state/story/story-clock.js'
import { retimeAt } from '../../state/story/player/retime.js'
import type { Story } from '../../state/story/story.js'
import { totalOf } from '../../state/story/timing.js'
import { idle, reelOf, shownAt, type Told } from './narrator-parts.js'
import { NOTHING, untaken, type Player, type Telling } from './telling-types.js'

type Move = (clock: StoryClock, now: number) => StoryClock

/** A told story's end still to come, so the clock is woken once more to stop there. */
const endAfter = (clock: StoryClock, t: number): number | undefined =>
  Number.isFinite(clock.end) && clock.end > t ? clock.end : undefined

/**
 * One story clock on the clock seam: one timer at a time, events landed in order, and taken back
 * with one rewind when the player moves story time behind them.
 */
export class Narrator {
  private held: StoryClock
  private story: Story | undefined
  private landed = 0
  private count = 0
  private cancel = idle
  private real: boolean
  private readonly telling: Telling
  private readonly told: Told

  constructor(telling: Telling, told: Told) {
    this.telling = telling
    this.told = told
    const now = telling.clock.now()
    const start = withSpeed(startClock(Infinity, now), told.speed, now)
    this.held = told.waits ? toggle(start, now) : start
    this.real = told.real
    telling.onToggle(() => this.toggle())
  }

  /** Tells the story as it now stands; open while more events may still come. */
  grow(story: Story, open: boolean): void {
    const end = open ? Infinity : totalOf(story.beats)
    const back = story.beats[this.count]?.start ?? Infinity
    this.held = extendClock(this.held, { end, back }, this.telling.clock.now())
    this.show(story)
    this.wake(false)
  }

  /** The same story in another timing, at the same moment of the same beat. */
  retell(story: Story, real: boolean): void {
    const told = this.story
    if (told === undefined) return
    this.real = real
    this.move((clock, now) => {
      const at = retimeAt(told.beats, story.beats, timeAt(clock, now))
      return seekTo({ ...clock, end: totalOf(story.beats) }, at, now)
    }, story)
  }

  controls(): Omit<Player, 'real'> {
    return {
      toggle: () => this.toggle(),
      seek: (t) => {
        this.move((clock, now) => seekTo(clock, t, now))
      },
      step: (by) => {
        this.move((clock, now) => stepBy(clock, this.story?.beats ?? [], { by, now }))
      },
      to: (index) => {
        this.move((clock, now) => stepTo(clock, this.story?.beats ?? [], { index, now }))
      },
      speed: (speed) => {
        this.move((clock, now) => withSpeed(clock, speed, now))
      },
    }
  }

  leave(): void {
    this.cancel()
    this.telling.onToggle(untaken)
    this.telling.onPlayer(undefined)
    this.telling.onShown(NOTHING)
    this.telling.onReel(undefined)
  }

  private show(story: Story): void {
    this.count = story.beats.length
    this.story = story
    const now = (): number => this.timeNow()
    this.telling.onReel(
      reelOf(story, now, {
        reduced: this.told.reduced,
        real: this.real,
        runId: this.telling.runId,
      }),
    )
  }

  private move(change: Move, story?: Story): void {
    const now = this.telling.clock.now()
    this.cancel()
    this.held = change(settle(this.held, now), now)
    if (story !== undefined) this.show(story)
    this.wake(true)
  }

  private timeNow(): number {
    const now = this.telling.clock.now()
    return timeAt(settle(this.held, now), now)
  }

  private land(story: Story, reached: number, rewind: boolean): void {
    if (rewind && reached < this.landed) {
      this.telling.dispatch({ type: 'rewind', events: story.events.slice(0, reached) })
    }
    for (const event of story.events.slice(this.landed, reached)) {
      this.telling.dispatch({ type: 'event', event })
    }
    this.landed = rewind ? reached : Math.max(this.landed, reached)
  }

  private wake(rewind: boolean): void {
    const { story, telling } = this
    if (story === undefined) return
    this.cancel()
    this.held = settle(this.held, telling.clock.now())
    const t = timeAt(this.held, telling.clock.now())
    this.land(story, landedAt(story.beats, t), rewind)
    telling.onShown(shownAt(story, t, this.held))
    const next = this.held.playing
      ? (nextChangeAt(story.beats, t) ?? endAfter(this.held, t))
      : undefined
    const wait = next === undefined ? undefined : Math.ceil((next - t) / this.held.speed)
    this.cancel =
      wait === undefined
        ? idle
        : telling.clock.after(wait, () => {
            this.wake(false)
          })
  }

  private toggle(): boolean {
    const now = this.telling.clock.now()
    this.held = settle(this.held, now)
    if (timeAt(this.held, now) >= this.held.end) return false
    this.held = toggle(this.held, now)
    this.wake(false)
    return true
  }
}
