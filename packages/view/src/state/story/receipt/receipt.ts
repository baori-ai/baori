import type { Event, Plan } from '@baori/contract'

import type { RunState } from '../../run-state.js'
import type { BeatKind } from '../beat-kind.js'
import { movesMoney, textOf } from '../caption-context.js'
import type { Stamp } from '../stamps/stamp-words.js'
import { capitalise, cutNear, quoted } from '../words.js'
import { costWords, evalWords, timeWords, toldWords, waitedFor } from './receipt-rows.js'

interface ReceiptRow {
  readonly label: string
  readonly text: string
}

export interface Receipt {
  readonly headline: string
  readonly rows: readonly ReceiptRow[]
}

interface ReceiptBeat {
  readonly kind: BeatKind
  readonly focus: string
  readonly caption: string
  readonly stamps: readonly Stamp[]
}

export interface ReceiptInput {
  readonly plan: Plan
  readonly events: readonly Event[]
  readonly beats: readonly ReceiptBeat[]
  readonly run: RunState
  readonly completed: boolean
}

const LONG_TEXT = 24

const stampsOf = (beats: readonly ReceiptBeat[], kinds: readonly BeatKind[]): readonly string[] =>
  beats
    .filter(({ kind }) => kinds.includes(kind))
    .flatMap(({ stamps }) => stamps.map(({ text }) => text))

const changed = ({ plan, beats, run, completed }: ReceiptInput): string => {
  if (!completed) return movesMoney(plan) ? 'Nothing. No money moved.' : 'Nothing.'
  const writes = beats.filter(({ kind }) => kind === 'write' || kind === 'fallback')
  return writes
    .flatMap(({ focus, stamps }) => {
      const reference = textOf(run.steps[focus]?.output, 'reference')
      return stamps.map(({ text }) =>
        reference === undefined ? text : `${text}, reference ${reference}`,
      )
    })
    .join('; ')
}

const decided = ({ beats }: ReceiptInput): string => {
  if (!beats.some(({ kind }) => kind === 'decision')) return 'No person was needed'
  return stampsOf(beats, ['answer']).join('; ')
}

const reply = ({ beats, run }: ReceiptInput): string => {
  const written = beats
    .filter(({ kind }) => kind === 'step')
    .map(({ focus }) => run.steps[focus]?.output)
    .filter((output): output is string => typeof output === 'string' && output.length >= LONG_TEXT)
    .at(-1)
  return written === undefined ? '' : quoted(cutNear(written, 90))
}

const headlineOf = ({ beats, completed }: ReceiptInput): string => {
  const said = beats
    .filter(({ kind }) => kind !== 'credits')
    .at(-1)
    ?.caption.split('. ')[0]
    ?.replace(/\.$/, '')
  return completed && said !== undefined ? said : 'Nothing changed'
}

/** What a run did, for the receipt at its end: fixed words over the plan and the events. */
export const receiptOf = (input: ReceiptInput): Receipt => {
  const rows: ReceiptRow[] = [
    { label: 'What changed', text: changed(input) },
    { label: 'Who decided', text: decided(input) },
    { label: 'Budget', text: stampsOf(input.beats, ['raised']).join('; ') },
    { label: 'Reply', text: reply(input) },
    { label: 'Who was told', text: toldWords(input.events).join('; ') },
    { label: 'Cost', text: costWords(input.run.cost, input.plan.budget) },
    { label: 'Evals', text: evalWords(input.events).join('; ') },
    { label: 'Real time', text: timeWords(input.run.durationMs, waitedFor(input.events)) },
  ]
  return { headline: headlineOf(input), rows: rows.filter(({ text }) => text !== '') }
}

/** The name of what arrived, from the run's input: the plan's noun, its id and its subject. */
export const ticketName = (input: unknown, noun: string): string => {
  const id = textOf(input, 'id')
  const subject = textOf(input, 'subject')
  const named = `The ${noun}`
  if (id === undefined && subject === undefined) return named
  return [id === undefined ? named : `${capitalise(noun)} ${id}`, subject]
    .filter(Boolean)
    .join(' · ')
}
