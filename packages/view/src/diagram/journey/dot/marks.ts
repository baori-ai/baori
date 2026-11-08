import { UNTRUSTED_STAMP } from '../../../state/story/stamps/stamp-words.js'
import { beatAt } from '../../../state/story/story-clock.js'

/** What the dot's badge says: a failure being handled, or a run that stopped. */
export type DotMark = 'failed' | 'stopped' | 'none'

export interface MarkBeat {
  readonly kind: string
  readonly focus: string
  readonly start: number
  readonly travel: number
  readonly duration: number
  readonly stamps: readonly { readonly text: string }[]
}

export interface DotMarks {
  readonly mark: DotMark
  /** Untrusted text has landed on the ticket, and the run goes on. */
  readonly untrusted: boolean
}

const landed = (beat: MarkBeat, t: number): boolean => t >= beat.start + beat.travel

/** The beat that stopped a run that did not complete: the last one before its finish. */
const stopOf = (beats: readonly MarkBeat[], completed: boolean): number => {
  if (completed) return -1
  const finish = beats.findIndex(({ kind }) => kind === 'finish')
  return finish - 1
}

const failing = (beats: readonly MarkBeat[], index: number, t: number): boolean => {
  const beat = beats[index]
  const next = beats[index + 1]
  if (beat === undefined) return false
  if (beat.kind === 'fallback') return true
  return next?.kind === 'fallback' && next.focus === beat.focus && landed(beat, t)
}

const stoppedBy = (beats: readonly MarkBeat[], stop: number, now: { index: number; t: number }) => {
  const beat = beats[stop]
  return beat !== undefined && (now.index > stop || (now.index === stop && landed(beat, now.t)))
}

const untrustedLanded = (beats: readonly MarkBeat[], index: number, t: number): boolean =>
  beats
    .slice(0, index + 1)
    .some(
      (beat, at) =>
        (at < index || landed(beat, t)) && beat.stamps.some(({ text }) => text === UNTRUSTED_STAMP),
    )

/** The dot's marks at story time t: its badge, and whether it carries untrusted text. */
export const dotMarks = (beats: readonly MarkBeat[], t: number, completed: boolean): DotMarks => {
  const index = beatAt(beats, t)
  const failed = failing(beats, index, t) ? 'failed' : 'none'
  const mark = stoppedBy(beats, stopOf(beats, completed), { index, t }) ? 'stopped' : failed
  return { mark, untrusted: mark !== 'stopped' && untrustedLanded(beats, index, t) }
}
