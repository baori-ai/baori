import type { Step } from '@baori/contract'

/** Each step kind in the Technical switch's words. */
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

/** A kind's word, or the unknown-kind word for a kind this view does not know. */
export const kindWord = (kind: string): string =>
  (kindWords as Readonly<Record<string, string>>)[kind] ?? UNKNOWN_KIND
