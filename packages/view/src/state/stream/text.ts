import type { Event } from '@baori/contract'

import { stepEvent, stringOf, type Value } from '../reduce-approval.js'
import { firstLine, type StepState } from '../run-state.js'

/** One piece of a streamed answer, under its sequence number within its attempt. */
export interface Piece {
  readonly sequence: number
  readonly text: string
}

/** The streamed text of a step's latest attempt, in sequence order, and whether it is the answer. */
export interface StreamText {
  readonly attemptId: string
  readonly pieces: readonly Piece[]
  readonly ended?: 'done' | 'cut'
}

/** What a reader sees of a step's streamed text. */
export type StreamState = 'waiting' | 'writing' | 'done' | 'cut'

/** An event the guard sends live only and never stores, so it has no seq and moves no place in the log. */
export const isLiveOnly = (event: Event): event is Extract<Event, { readonly type: 'CUSTOM' }> =>
  event.type === 'CUSTOM' && event.name === 'model.text'

const numberIn = (value: Value, key: string): number | undefined => {
  const found = value[key]
  return typeof found === 'number' && Number.isInteger(found) ? found : undefined
}

const placed = (pieces: readonly Piece[], piece: Piece): readonly Piece[] =>
  pieces.some(({ sequence }) => sequence === piece.sequence)
    ? pieces
    : [...pieces, piece].sort((one, other) => one.sequence - other.sequence)

/** A model.text on its step: pieces in sequence order, a repeat dropped, a new attempt starting afresh. */
export const textArrived =
  (value: Value) =>
  (step: StepState): StepState => {
    const attemptId = stringOf(value, 'attemptId')
    const sequence = numberIn(value, 'sequence')
    const text = stringOf(value, 'text')
    if (attemptId === undefined || sequence === undefined || text === undefined) return step
    const held = step.stream
    const fresh = held?.attemptId !== attemptId || (held.ended !== undefined && sequence === 1)
    const pieces = fresh ? [] : held.pieces
    return { ...step, stream: { attemptId, pieces: placed(pieces, { sequence, text }) } }
  }

/** A model.attempt ends the streamed text of its own attempt: the answer when it was answered, cut off otherwise. */
export const attemptEnded =
  (value: Value) =>
  (step: StepState): StepState => {
    const held = step.stream
    const attempt = numberIn(value, 'attempt')
    if (held?.attemptId !== `${step.path}/${String(attempt)}`) return step
    const ended = stringOf(value, 'outcome') === 'answered' ? 'done' : 'cut'
    return { ...step, stream: { ...held, ended } }
  }

/** The streamed text so far, joined in sequence order. */
export const joinedText = (stream: StreamText): string =>
  stream.pieces.map(({ text }) => text).join('')

/** Where a live AI step's text stands; a step whose data is not public writes with no words shown. */
export const streamState = (
  step: StepState | undefined,
  hidden = false,
): StreamState | undefined => {
  if (step?.kind !== 'ai') return undefined
  const stream = step.stream
  if (stream !== undefined) return stream.ended ?? (step.status === 'failed' ? 'cut' : 'writing')
  if (step.status !== 'running') return undefined
  return hidden ? 'writing' : 'waiting'
}

const marksNonPublic = (value: unknown): boolean => {
  if (Array.isArray(value)) return value.some(marksNonPublic)
  if (typeof value !== 'object' || value === null) return false
  return Object.entries(value).some(
    ([key, inner]) => (key === 'dataClass' && inner !== 'public') || marksNonPublic(inner),
  )
}

/** Whether a step's answer is never streamed: its output schema marks a field other than public, as the guard reads it. */
export const textHidden = (output: unknown): boolean => marksNonPublic(output)

export const STREAM_WORDS: Readonly<Record<StreamState, string>> = {
  waiting: 'Waiting for the first words',
  writing: 'Writing',
  done: 'Done',
  cut: 'Cut off: this partial text is not the answer',
}

const LINE = 48

/** The newest words of a streamed text, for the short live line on its step. */
export const newestWords = (text: string, most = LINE): string => {
  const flat = text.replace(/\s+/g, ' ').trim()
  if (flat.length <= most) return flat
  const tail = flat.slice(-most)
  const space = tail.indexOf(' ')
  return `…${space > 0 && space < most / 2 ? tail.slice(space + 1) : tail}`
}

/** Keeps the mode model.mode names on its step, and the first line of why it runs live. */
export const modelMode = stepEvent((value) => (step) => {
  const mode = stringOf(value, 'mode')
  const reason = stringOf(value, 'reason')
  return mode === undefined
    ? step
    : {
        ...step,
        modelMode: { mode, ...(reason === undefined ? {} : { reason: firstLine(reason) }) },
      }
})
