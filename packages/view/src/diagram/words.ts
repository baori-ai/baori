import type { Step } from '@baori/contract'

import type { StepStatus } from '../state/run-state.js'

export const kindWords: Readonly<Record<Step['kind'], string>> = {
  tool: 'tool',
  ai: 'ai step',
  code: 'code',
  gate: 'gate',
  approval: 'approval',
  notify: 'notification',
  wait: 'wait',
  waitFor: 'wait for event',
  agent: 'sub-agent',
  parallel: 'parallel',
  sequence: 'sequence',
  each: 'for each',
  reduce: 'go through, carrying something along',
  research: 'research',
  memory: 'memory',
  knowledge: 'knowledge',
}

export const UNKNOWN_KIND = 'unknown kind'
export const NO_TITLE = 'This step has no sentence in the plan'

export const kindWord = (kind: string): string =>
  (kindWords as Readonly<Record<string, string>>)[kind] ?? UNKNOWN_KIND

export type StatusWord = StepStatus | 'idle'

const statusWords: Readonly<Record<StatusWord, string>> = {
  idle: 'not run',
  running: 'running',
  waiting: 'waiting',
  done: 'done',
  failed: 'failed',
  skipped: 'skipped',
  stopped: 'stopped',
  unknown: 'outcome unknown, reconciling',
  parked: 'parked',
}

export const statusWord = (status: StatusWord): string => statusWords[status]

const tones: Readonly<Record<StatusWord, string>> = {
  idle: 'idle',
  running: 'water',
  waiting: 'attention',
  done: 'done',
  failed: 'attention',
  skipped: 'muted',
  stopped: 'attention',
  unknown: 'attention',
  parked: 'attention',
}

export const toneOf = (status: StatusWord): string => tones[status]

export const conditionOf = (step: Step): string | undefined =>
  (step as { readonly condition?: { readonly label?: string } }).condition?.label

export const titleOf = (step: Step): string => step.title ?? step.id

export const peopleOf = (step: Step): string => {
  const approval = step as {
    readonly approvers?: readonly string[]
    readonly within?: string
  }
  const who = (approval.approvers ?? []).join(', ')
  return approval.within === undefined ? who : `${who}, within ${approval.within}`
}

/** A loop's word with how many items it has gone through: for each, 3 items. */
export const loopWords = (kind: string, items: number): string =>
  `${kindWord(kind)}, ${String(items)} ${items === 1 ? 'item' : 'items'}`
