import { walkPlan, type Plan } from '@baori/contract'

import type { CompileWarning } from '../unused.js'

/** The most top-level entries a flow holds before the build suggests a sub-agent. */
export const maxEntries = 15
/** The most children a parallel group holds before the build suggests a sub-agent. */
export const maxParallel = 5

const suggestion = 'Move part of it into a sub-agent so each flow stays short and clear.'

/**
 * Warnings for a flow that has grown long: more than 15 top-level entries, or a parallel group with
 * more than 5 children. The warning names the agent file; the build still succeeds.
 */
export function longFlowWarnings(plan: Plan, file: string): CompileWarning[] {
  const warnings: CompileWarning[] = []
  if (plan.steps.length > maxEntries) {
    warnings.push({
      file,
      message: `The flow has ${String(plan.steps.length)} top-level steps, more than ${String(maxEntries)}. ${suggestion}`,
    })
  }
  walkPlan(plan, (step) => {
    if (step.kind === 'parallel' && step.steps.length > maxParallel) {
      warnings.push({
        file,
        message: `A parallel group has ${String(step.steps.length)} children, more than ${String(maxParallel)}. ${suggestion}`,
      })
    }
  })
  return warnings
}
