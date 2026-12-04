import type { Step } from '@baori/contract'

/** A step card's icon: a name the view's icon set draws, from the mock's set. */
export type StepIconName =
  | 'mail'
  | 'book'
  | 'search'
  | 'spark'
  | 'question'
  | 'box'
  | 'shield'
  | 'user-check'
  | 'clock'
  | 'coin'
  | 'bell'
  | 'flag'
  | 'code'

/**
 * How a step's icon reacts once when Bao reaches it, as the mock README's table says: the envelope bounces, the pages
 * turn, the magnifier scans, the sparkle pulses, the diamond turns to a tick, the icon hops, the gauge settles, the
 * ring runs, the dial runs down, the coin flips, the notebook opens and closes, the bell rings, the flag waves.
 */
export type StepReaction =
  | 'bounce'
  | 'pages'
  | 'scan'
  | 'pulse'
  | 'tick'
  | 'hop'
  | 'gauge'
  | 'ring'
  | 'dial'
  | 'flip'
  | 'notebook'
  | 'bell'
  | 'wave'

export interface StepIcon {
  readonly icon: StepIconName
  readonly reaction: StepReaction
}

const BY_KIND: Readonly<Record<string, StepIcon>> = {
  knowledge: { icon: 'search', reaction: 'scan' },
  ai: { icon: 'spark', reaction: 'pulse' },
  gate: { icon: 'question', reaction: 'tick' },
  agent: { icon: 'shield', reaction: 'gauge' },
  approval: { icon: 'user-check', reaction: 'ring' },
  wait: { icon: 'clock', reaction: 'dial' },
  waitFor: { icon: 'clock', reaction: 'dial' },
  notify: { icon: 'bell', reaction: 'bell' },
  code: { icon: 'code', reaction: 'hop' },
}

/** The ticket that starts a run: an envelope that bounces as the letter lands. */
export const ENTRY_ICON: StepIcon = { icon: 'mail', reaction: 'bounce' }

/** The end of the plan: a flag that waves. */
export const OUTPUT_ICON: StepIcon = { icon: 'flag', reaction: 'wave' }

/** A step's icon and its reaction, by its kind: a tool by whether it writes, a memory by whether it recalls. */
export const stepIcon = (step: Step): StepIcon => {
  if (step.kind === 'tool') {
    return step.access === 'write'
      ? { icon: 'coin', reaction: 'flip' }
      : { icon: 'box', reaction: 'hop' }
  }
  if (step.kind === 'memory') {
    return step.verb === 'recall'
      ? { icon: 'book', reaction: 'pages' }
      : { icon: 'book', reaction: 'notebook' }
  }
  return BY_KIND[step.kind] ?? { icon: 'box', reaction: 'hop' }
}
