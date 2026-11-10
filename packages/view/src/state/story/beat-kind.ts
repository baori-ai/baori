import type { Plan, Step } from '@baori/contract'

import { parentPath, stepAt } from '../plan-lookup.js'

export type BeatKind =
  | 'title'
  | 'enter'
  | 'step'
  | 'gate'
  | 'parallel'
  | 'dive'
  | 'inner'
  | 'surface'
  | 'decision'
  | 'skipped'
  | 'answer'
  | 'expired'
  | 'budget'
  | 'raised'
  | 'wait'
  | 'write'
  | 'fallback'
  | 'notify'
  | 'finish'
  | 'credits'

export interface Beat {
  readonly kind: BeatKind
  readonly focus: string
  readonly from: number
  readonly to: number
}

const BY_STEP: Readonly<Partial<Record<Step['kind'], BeatKind>>> = {
  gate: 'gate',
  parallel: 'parallel',
  agent: 'dive',
  approval: 'decision',
  wait: 'wait',
  notify: 'notify',
}

const isWrite = (step: Step | undefined): boolean =>
  step?.kind === 'tool' && step.access === 'write'

export const parentKind = (plan: Plan, path: string): string | undefined => {
  const parent = parentPath(path)
  return parent === undefined ? undefined : stepAt(plan, parent)?.kind
}

export const kindOfStep = (plan: Plan, path: string): BeatKind => {
  if (parentKind(plan, path) === 'agent') return 'inner'
  const step = stepAt(plan, path)
  if (step === undefined) return 'step'
  if (isWrite(step)) return 'write'
  return BY_STEP[step.kind] ?? 'step'
}
