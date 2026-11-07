import type { Plan, Step } from './types.js'

/** One step of a plan as a reader meets it: its place, its depth and its own sentence, if the plan has one. */
export interface ExplainedStep {
  readonly path: string
  readonly depth: number
  readonly title?: string
}

const innerSteps = (step: Step): readonly Step[] => {
  if (step.kind === 'agent') return step.plan.steps
  return 'steps' in step && Array.isArray(step.steps) ? step.steps : []
}

const walk = (steps: readonly Step[], prefix: string, depth: number): readonly ExplainedStep[] =>
  steps.flatMap((step) => {
    const path = prefix === '' ? step.id : `${prefix}.${step.id}`
    const own: ExplainedStep = {
      path,
      depth,
      ...(step.title === undefined ? {} : { title: step.title }),
    }
    return [own, ...walk(innerSteps(step), path, depth + 1)]
  })

/**
 * The sentences of a plan in flow order, read from the plan and never composed. A step with no title
 * has none here, so each reader says so in its own words. It imports no validator, so a view can use it.
 */
export const explainSteps = (plan: Pick<Plan, 'steps'>): readonly ExplainedStep[] =>
  walk(plan.steps, '', 0)
