import type { Step } from '@baori/contract'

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
