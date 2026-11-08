import type { Timing } from './timing.js'

export interface StoryClock {
  readonly at: number
  readonly anchor: number
  readonly playing: boolean
  readonly speed: number
  readonly end: number
}

export type Speed = 0.5 | 1 | 2

export interface Landing {
  readonly start: number
  readonly travel: number
  readonly to: number
}

export const startClock = (end: number, now: number): StoryClock => ({
  at: 0,
  anchor: now,
  playing: end > 0,
  speed: 1,
  end,
})

/** Story time at a moment: speed times the time played since the anchor, never past the end. */
export const timeAt = (clock: StoryClock, now: number): number =>
  clock.playing ? Math.min(clock.end, clock.at + (now - clock.anchor) * clock.speed) : clock.at

const rebase = (clock: StoryClock, now: number): StoryClock => ({
  ...clock,
  at: timeAt(clock, now),
  anchor: now,
})

export const pause = (clock: StoryClock, now: number): StoryClock => ({
  ...rebase(clock, now),
  playing: false,
})

export const play = (clock: StoryClock, now: number): StoryClock => {
  const based = rebase(clock, now)
  return { ...based, playing: based.at < clock.end }
}

export const toggle = (clock: StoryClock, now: number): StoryClock =>
  clock.playing ? pause(clock, now) : play(clock, now)

export const withSpeed = (clock: StoryClock, speed: Speed, now: number): StoryClock => ({
  ...rebase(clock, now),
  speed,
})

/** Moves story time to t within the story, keeping play, and stops at the end. */
export const seekTo = (clock: StoryClock, t: number, now: number): StoryClock => {
  const at = Math.min(clock.end, Math.max(0, t))
  return { ...clock, at, anchor: now, playing: clock.playing && at < clock.end }
}

/** At or past the end the clock stops playing and holds the last moment. */
export const settle = (clock: StoryClock, now: number): StoryClock =>
  clock.playing && timeAt(clock, now) >= clock.end ? pause(clock, now) : clock

export const beatAt = (timeline: readonly Timing[], t: number): number =>
  timeline.reduce((held, beat, at) => (beat.start <= t ? at : held), timeline.length > 0 ? 0 : -1)

export const settledAt = (timeline: readonly Timing[], index: number): number => {
  const beat = timeline[index]
  return beat === undefined ? 0 : beat.start + beat.travel
}

/** Moves the clock to a beat's settled moment; a beat outside the story leaves it as it was. */
export const stepTo = (
  clock: StoryClock,
  timeline: readonly Timing[],
  target: { readonly index: number; readonly now: number },
): StoryClock => {
  if (target.index < 0 || target.index >= timeline.length) return clock
  const at = settledAt(timeline, target.index)
  return { ...clock, at, anchor: target.now, playing: clock.playing && at < clock.end }
}

export const stepBy = (
  clock: StoryClock,
  timeline: readonly Timing[],
  move: { readonly by: number; readonly now: number },
): StoryClock => {
  const index = beatAt(timeline, timeAt(clock, move.now)) + move.by
  return stepTo(clock, timeline, { index, now: move.now })
}

/** How many events have landed at t: a beat's events land at its start plus its travel. */
export const landedAt = (story: readonly Landing[], t: number): number =>
  story.reduce((held, beat) => (beat.start + beat.travel <= t ? beat.to : held), 0)

/** The next beat start or landing after t, or undefined once the last events have landed. */
export const nextChangeAt = (timeline: readonly Timing[], t: number): number | undefined => {
  const moments = timeline.flatMap((beat) => [beat.start, beat.start + beat.travel])
  const later = moments.filter((moment) => moment > t)
  return later.length === 0 ? undefined : Math.min(...later)
}

/** A story that grows: a new end, and t back to where the new beats begin if it ran past it. */
export const extendClock = (
  clock: StoryClock,
  change: { readonly end: number; readonly back: number },
  now: number,
): StoryClock => {
  const paused = !clock.playing && clock.at < clock.end
  const at = Math.min(timeAt(clock, now), change.back)
  return { ...clock, at, anchor: now, end: change.end, playing: !paused && at < change.end }
}
