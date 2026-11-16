import { readFileSync } from 'node:fs'
import { join } from 'node:path'

import type { Event, Plan, Step } from '@baori/contract'

import { packageRoot } from './bundle-support.js'
import { custom, made, refundPlan, stepRef } from './events-support.js'

export interface BoardRow {
  readonly start: string
  readonly chapter: string
  readonly kind: string
  readonly focus: string
  readonly caption: string
  readonly stamps: readonly string[]
}

const board = (): string =>
  readFileSync(join(packageRoot, '../../docs/design/living-view-journey/storyboard.md'), 'utf8')

const rowOf = (line: string): BoardRow => {
  const cells = line.split(/ +\| +/).map((cell) => cell.replace(/^\| ?/, '').trim())
  const [, start = '', chapter = '', beat = '', , caption = '', last = ''] = cells
  const stamps = last.replace(/\|$/, '').trim()
  const [kind = '', focus = ''] = beat.split(' ')
  return {
    start: start.replace(' s', ''),
    chapter,
    kind,
    focus: focus.replaceAll('`', ''),
    caption,
    stamps: stamps === '' ? [] : stamps.split(', '),
  }
}

/** The rows of one storyboard table, from the title to the credits. */
export const boardRows = (heading: string): readonly BoardRow[] => {
  const section = board().split(`## ${heading}`)[1]?.split('\n## ')[0] ?? ''
  return section
    .split('\n')
    .filter((line) => /^\| \d+ +\|/.test(line))
    .map(rowOf)
}

export const APPROVED = 'Approved with a change'
export const EXPIRED = 'Nobody answered in time'

export const started = (seq = 1, input: object = { subject: 'Hello', body: 'Hi' }): Event =>
  made(seq, {
    type: 'RUN_STARTED',
    agent: 'refund',
    version: '1',
    mode: 'fakes',
    threadId: 't',
    input,
  })

export const begin = (seq: number, path: string, kind = 'tool'): Event =>
  made(seq, { type: 'STEP_STARTED', stepName: path, step: { ...stepRef(path, kind), attempt: 1 } })

export const again = (seq: number, path: string, kind = 'tool'): Event =>
  made(seq, { type: 'STEP_STARTED', stepName: path, step: { ...stepRef(path, kind), attempt: 2 } })

export const end = (seq: number, path: string, fields: object = {}): Event =>
  made(seq, {
    type: 'STEP_FINISHED',
    stepName: path,
    step: stepRef(path),
    status: 'done',
    ...fields,
  })

export const finished = (seq: number, fields: object): Event =>
  made(seq, { type: 'RUN_FINISHED', ...fields })

export { custom }

export const planOf = (...steps: Step[]): Plan => ({
  ...refundPlan(),
  steps: steps as Plan['steps'],
})

/** A story's beats without its title and credits: the beats the events open. */
export const unframed = <B extends { readonly kind: string }>(beats: readonly B[]): readonly B[] =>
  beats.filter(({ kind }) => kind !== 'title' && kind !== 'credits')

/** A plan without some of its top-level keys, as a plan compiled before them reads. */
export const without = (plan: Plan, ...keys: readonly string[]): Plan =>
  Object.fromEntries(Object.entries(plan).filter(([key]) => !keys.includes(key))) as unknown as Plan

/** A table's length at story speed, from its heading line. */
export const boardTotal = (heading: string): string =>
  /· ([\d.]+) s at story speed/.exec(board().split(`## ${heading}`)[1] ?? '')?.[1] ?? ''
