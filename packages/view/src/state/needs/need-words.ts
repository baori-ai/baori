import type { Plan, Step } from '@baori/contract'

import { numberedSteps } from '../parts/plan-parts.js'
import { findStep } from '../plan-lookup.js'

/**
 * The plain words of a Needs you item, built from the plan: who asks ("Refund agent"), where ("step 9 of 16 · When
 * order total is over 100") and the question itself ("Issue the refund, when order total is over 100?"). No id, kind
 * key or step key is ever a heading.
 */

/** "Refund agent" from the agent's name; nothing when the run names no agent. */
export const agentWords = (agent: string): string =>
  agent === '' ? '' : `${agent.charAt(0).toUpperCase()}${agent.slice(1)} agent`

const firstClause = (title: string): string => {
  const comma = title.indexOf(',')
  return (comma === -1 ? title : title.slice(0, comma)).trim()
}

const labelOf = (step: Step): string | undefined =>
  (step as { readonly condition?: { readonly label?: string } }).condition?.label

const bindsOf = (step: Step): string | undefined => (step as { readonly binds?: string }).binds

/** "step 9 of 16 · When order total is over 100", when the plan holds the step. */
export const stepWords = (plan: Plan | undefined, path: string): string | undefined => {
  if (plan === undefined || path === '') return undefined
  const steps = numberedSteps(plan.steps)
  const found = steps.find((one) => one.path === path)
  if (found === undefined) return undefined
  const title = found.step.title === undefined ? '' : ` · ${firstClause(found.step.title)}`
  return `step ${String(found.number)} of ${String(steps.length)}${title}`
}

/** An approval's question from what it lets happen and when: "Issue the refund, when order total is over 100?" */
export const approvalQuestion = (plan: Plan | undefined, path: string): string | undefined => {
  const step = plan === undefined ? undefined : findStep(plan.steps, path)
  if (plan === undefined || step?.kind !== 'approval') return undefined
  const binds = bindsOf(step)
  const bound = binds === undefined ? undefined : findStep(plan.steps, binds)
  const act = bound?.title === undefined ? 'Let the agent go on' : firstClause(bound.title)
  const label = labelOf(step)
  return label === undefined ? `${act}?` : `${act}, ${label}?`
}
