import type { Beat, BeatKind } from './beat-kind.js'

export interface Pace {
  readonly travel: number
  readonly rest: number
  readonly hold: number
}

export type PaceName = 'slow' | 'normal' | 'fast'

export const PACES: Readonly<Record<PaceName, Pace>> = {
  slow: { travel: 1200, rest: 3600, hold: 12000 },
  normal: { travel: 900, rest: 2500, hold: 9000 },
  fast: { travel: 600, rest: 1500, hold: 6000 },
}

export interface Timing {
  readonly start: number
  readonly travel: number
  readonly duration: number
}

export interface TimingOptions {
  readonly pace: Pace
  readonly reduced: boolean
}

interface Share {
  readonly travel: number
  readonly rest: number
}

const SHARES: Readonly<Record<BeatKind, Share>> = {
  enter: { travel: 1, rest: 1.2 },
  step: { travel: 1, rest: 1.1 },
  gate: { travel: 1, rest: 0.9 },
  parallel: { travel: 1, rest: 1.5 },
  dive: { travel: 1, rest: 1.1 },
  inner: { travel: 0.7, rest: 0.9 },
  surface: { travel: 0.7, rest: 1.2 },
  decision: { travel: 1, rest: 0 },
  skipped: { travel: 1, rest: 0.9 },
  answer: { travel: 0, rest: 1.5 },
  expired: { travel: 0, rest: 1.8 },
  wait: { travel: 1, rest: 1.1 },
  write: { travel: 1, rest: 1.4 },
  fallback: { travel: 0.6, rest: 1.6 },
  notify: { travel: 1, rest: 1.1 },
  finish: { travel: 1, rest: 2.4 },
}

const partsOf = (kind: BeatKind, { pace, reduced }: TimingOptions): Share => {
  const share = SHARES[kind]
  const rest = kind === 'decision' ? pace.hold : Math.round(pace.rest * share.rest)
  return { travel: reduced ? 0 : Math.round(pace.travel * share.travel), rest }
}

/** Each beat's start, travel and duration in story time: travel, then rest, one after another. */
export const timeBeats = <B extends Beat>(
  beats: readonly B[],
  options: TimingOptions,
): readonly (B & Timing)[] => {
  let start = 0
  return beats.map((beat) => {
    const { travel, rest } = partsOf(beat.kind, options)
    const timed = { ...beat, start, travel, duration: travel + rest }
    start += timed.duration
    return timed
  })
}

export const totalOf = (timeline: readonly Timing[]): number => {
  const last = timeline.at(-1)
  return last === undefined ? 0 : last.start + last.duration
}
