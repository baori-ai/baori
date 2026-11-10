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
  /** Real time: each beat lasts as long as it really took, from the events' timestamps. */
  readonly real?: boolean
}

export const REAL_FLOOR = 400
export const REAL_CAP = 30_000

interface Share {
  readonly travel: number
  readonly rest: number
}

const SHARES: Readonly<Record<BeatKind, Share>> = {
  title: { travel: 0, rest: 2.6 },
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
  budget: { travel: 1, rest: 1.8 },
  raised: { travel: 0, rest: 1.5 },
  wait: { travel: 1, rest: 1.1 },
  write: { travel: 1, rest: 1.4 },
  fallback: { travel: 0.6, rest: 1.6 },
  notify: { travel: 1, rest: 1.1 },
  finish: { travel: 1, rest: 2.4 },
  credits: { travel: 0, rest: 3 },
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

const FRAMES: ReadonlySet<BeatKind> = new Set(['title', 'credits'])

const ownTime = (beat: Beat, next: Beat): boolean => FRAMES.has(beat.kind) || FRAMES.has(next.kind)

/**
 * Real time: the gap to the next beat's first event, from 400 ms so the eye can land to 30 s.
 * A frame, and the beat before one, keep their own story time: no event marks where they end.
 */
export const timeBeatsReal = <B extends Beat>(
  beats: readonly B[],
  stamps: readonly number[],
  options: TimingOptions,
): readonly (B & Timing)[] => {
  let start = 0
  return beats.map((beat, at) => {
    const parts = partsOf(beat.kind, options)
    const next = beats[at + 1]
    const gap =
      next === undefined || ownTime(beat, next)
        ? parts.travel + parts.rest
        : (stamps[next.from] ?? 0) - (stamps[beat.from] ?? 0)
    const duration = Math.min(REAL_CAP, Math.max(REAL_FLOOR, gap))
    const timed = { ...beat, start, travel: Math.min(parts.travel, duration / 2), duration }
    start += duration
    return timed
  })
}

export const totalOf = (timeline: readonly Timing[]): number => {
  const last = timeline.at(-1)
  return last === undefined ? 0 : last.start + last.duration
}
