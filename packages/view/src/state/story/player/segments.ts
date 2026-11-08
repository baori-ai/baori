import type { BeatKind } from '../beat-kind.js'
import type { Chapter } from '../chapters.js'
import type { Timing } from '../timing.js'

interface Placed extends Timing {
  readonly chapter: Chapter
  readonly kind: BeatKind
}

export interface Segment {
  readonly chapter: Chapter
  readonly start: number
  readonly end: number
  readonly first: number
}

const SECOND = 1000

/** Neighbouring beats of one chapter as one stretch of the timeline. */
export const chapterSegments = (beats: readonly Placed[]): readonly Segment[] =>
  beats.reduce<readonly Segment[]>((segments, beat, at) => {
    const end = beat.start + beat.duration
    const last = segments.at(-1)
    return last?.chapter === beat.chapter
      ? [...segments.slice(0, -1), { ...last, end }]
      : [...segments, { chapter: beat.chapter, start: beat.start, end, first: at }]
  }, [])

/** The first beat where a person decides, or -1 when nobody is asked. */
export const decisionAt = (beats: readonly Placed[]): number =>
  beats.findIndex((beat) => beat.kind === 'decision')

/** Story time as minutes and seconds, to the nearest second. */
export const clockWords = (ms: number): string => {
  const seconds = Math.max(0, Math.round(ms / SECOND))
  return `${String(Math.floor(seconds / 60))}:${String(seconds % 60).padStart(2, '0')}`
}
