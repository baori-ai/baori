import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'

import type { Event, Plan } from '@baori/contract'

import type { ApprovalState, RunState, StepState } from '../src/state/run-state.js'

const resolver = createRequire(import.meta.url)

export const exampleFile = (name: string): string =>
  readFileSync(resolver.resolve(`@baori/contract/examples/refund/${name}`), 'utf8')

export const eventsOf = (name: string): Event[] =>
  exampleFile(name)
    .trim()
    .split('\n')
    .map((line) => JSON.parse(line) as Event)

export const refundEvents = (): Event[] => eventsOf('events.jsonl')
export const refundPlan = (): Plan => JSON.parse(exampleFile('plan.json')) as Plan

export const made = (seq: number, fields: object): Event =>
  ({ timestamp: 1000 + seq, runId: 'run_x', seq, ...fields }) as Event

export const custom = (seq: number, name: string, value: object): Event =>
  made(seq, { type: 'CUSTOM', name, value })

export const stepRef = (
  path: string,
  kind = 'tool',
): { readonly id: string; readonly path: string; readonly kind: string } => ({
  id: path,
  path,
  kind,
})

export const stepOf = (run: RunState, path: string): StepState | undefined => run.steps[path]
export const approvalOf = (run: RunState, path: string): ApprovalState | undefined =>
  run.approvals[path]

/** One of the streams in `recordings/`: a hand-written one of the storyboard, or a run a guard sent. */
export const recorded = (name: string): Event[] =>
  readFileSync(new URL(`recordings/${name}`, import.meta.url), 'utf8')
    .trim()
    .split('\n')
    .map((line) => JSON.parse(line) as Event)
