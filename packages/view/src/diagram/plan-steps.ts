import type { Plan, Step } from '@baori/contract'

import type { BindsRef } from '../state/run-state.js'
import { titleOf } from './words.js'

export const grouped = (step: Step): readonly Step[] | undefined =>
  'steps' in step ? step.steps : undefined

export const joined = (prefix: string, id: string): string =>
  prefix === '' ? id : `${prefix}.${id}`

export const stepTotal = (steps: readonly Step[]): number =>
  steps.reduce((total, step) => {
    const inner = step.kind === 'agent' ? step.plan.steps : (grouped(step) ?? [])
    return total + 1 + stepTotal(inner)
  }, 0)

const stepsInside = (step: Step): readonly Step[] => [
  ...(step.kind === 'agent' ? step.plan.steps : (grouped(step) ?? [])),
  ...(step.orUse === undefined ? [] : [step.orUse]),
]

export const findStep = (steps: readonly Step[], path: string, prefix = ''): Step | undefined => {
  for (const step of steps) {
    const own = joined(prefix, step.id)
    if (own === path) return step
    const found = path.startsWith(`${own}.`) ? findStep(stepsInside(step), path, own) : undefined
    if (found !== undefined) return found
  }
  return undefined
}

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
