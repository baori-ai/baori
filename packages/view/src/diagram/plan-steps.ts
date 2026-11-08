import type { Plan, Step } from '@baori/contract'

import { findStep, grouped } from '../state/plan-lookup.js'
import type { BindsRef } from '../state/run-state.js'
import { titleOf } from './words.js'

export { findStep, grouped, joined } from '../state/plan-lookup.js'

export const stepTotal = (steps: readonly Step[]): number =>
  steps.reduce((total, step) => {
    const inner = step.kind === 'agent' ? step.plan.steps : (grouped(step) ?? [])
    return total + 1 + stepTotal(inner)
  }, 0)

export interface BoundWrite {
  readonly title: string
  readonly tool?: string
}

const writeOf = (bound: Step): BoundWrite => ({
  title: titleOf(bound),
  ...(bound.kind === 'tool' ? { tool: bound.tool } : {}),
})

const stepOfPath = (plan: Plan | undefined, path: string | undefined): Step | undefined =>
  path === undefined ? undefined : findStep(plan?.steps ?? [], path)

/**
 * The write an approval binds, from its plan step or else from its event's `binds`, with the tool
 * only where the plan's step names one. Nothing is said that neither of them says.
 */
export const boundWrite = (
  plan: Plan | undefined,
  approval: Step | undefined,
  binds: BindsRef | undefined,
): BoundWrite | undefined => {
  const planned = approval?.kind === 'approval' ? approval.binds : undefined
  const bound = stepOfPath(plan, planned ?? binds?.path)
  if (bound !== undefined) return writeOf(bound)
  return binds?.title === undefined ? undefined : { title: binds.title }
}
