import type { Step } from '@baori/contract'

import { UNKNOWN_KIND, type StatusWord } from '../words.js'

export type PlainStatus = StatusWord | 'next'

const KINDS: Readonly<Record<string, string>> = {
  code: 'Rule',
  knowledge: 'Reads',
  gate: 'Check',
  approval: 'A person decides',
  wait: 'Waits',
  waitFor: 'Waits',
  notify: 'Tells',
  agent: 'Small agent',
  parallel: 'Both at once',
  sequence: 'In order',
  each: 'For each',
  memory: 'Remembers',
  reduce: 'Combines',
  research: 'Researches',
}

/** A memory step's verb in plain words; a memory step with no verb this view knows says it remembers. */
const MEMORY_VERBS: Readonly<Record<string, string>> = { recall: 'Recalls', remember: 'Notes down' }

const MODELS: Readonly<Record<string, string>> = {
  cheap: 'AI · quick model',
  strong: 'AI · strong model',
}

const STATUSES: Readonly<Record<PlainStatus, string>> = {
  idle: '',
  next: 'Next',
  running: 'Working',
  waiting: 'Waiting',
  done: 'Done',
  failed: 'Failed',
  skipped: 'Not needed',
  stopped: 'Stopped',
  unknown: 'Outcome unknown',
  parked: 'Parked',
}

const fieldOf = (step: Step, name: string): unknown =>
  (step as unknown as Readonly<Record<string, unknown>>)[name]

/** The plain kind line a story shows above a step's title. */
export const plainKind = (step: Step): string => {
  if (step.kind === 'ai') return MODELS[String(fieldOf(step, 'model'))] ?? 'AI'
  if (step.kind === 'tool') return fieldOf(step, 'access') === 'write' ? 'Changes data' : 'Looks up'
  if (step.kind === 'memory') {
    const word = MEMORY_VERBS[String(fieldOf(step, 'verb'))]
    if (word !== undefined) return word
  }
  return KINDS[step.kind] ?? UNKNOWN_KIND
}

/** The plain word on a step's status chip; an idle step has none. */
export const plainStatus = (status: PlainStatus): string => STATUSES[status]

/** What a gate checks, said as a statement: its label without a leading "unless". */
export const gateQuestion = (step: Step): string => {
  const label = (fieldOf(step, 'condition') as { readonly label?: string } | undefined)?.label
  return (label ?? step.title ?? step.id).replace(/^unless /, '')
}

/** Where a gate hands the ticket when it stops, in words, when the plan names it. */
export const gateElse = (step: Step): string | undefined => {
  const to = (fieldOf(step, 'otherwise') as { readonly to?: string } | undefined)?.to
  return to === undefined ? undefined : `No: to ${to.replace(/-/g, ' ')}`
}

/** A sub-agent's own name from its plan, or the step's title when it has none. */
export const agentName = (step: Step): string =>
  (fieldOf(step, 'plan') as { readonly title?: string } | undefined)?.title ?? step.title ?? step.id
