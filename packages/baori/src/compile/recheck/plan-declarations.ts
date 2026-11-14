import type { AgentManifest, Plan, Step } from '@baori/contract'

import { evaluatorStopped } from '../../errors/flow.js'
import type { Project } from '../../project/load-project.js'

/** Whom a part of the plan answers to: the agent whose agent.yaml declares its tools. */
interface Owner {
  readonly agent: string
  readonly manifest: AgentManifest
}

function accessOf(manifest: AgentManifest, tool: string): string | undefined {
  const entry = manifest.tools?.[tool]
  if (entry === undefined) return undefined
  return typeof entry === 'string' ? entry : entry.access
}

function connectionWhy(step: Step & { kind: 'tool' }, { agent, manifest }: Owner) {
  const connection: unknown = Reflect.get(step, 'connection')
  if (typeof connection !== 'string' || step.tool.includes('/')) return undefined
  const grant = `${connection}:${step.access}`
  if ((manifest.connections ?? []).includes(grant)) return undefined
  return `its plan has the tool ${step.tool} reach ${connection}, which the agent.yaml of ${agent} does not grant as ${grant}`
}

function toolWhy(step: Step, owner: Owner): string | undefined {
  if (step.kind !== 'tool') return undefined
  const declared = accessOf(owner.manifest, step.tool)
  if (declared === undefined) {
    return `its plan names the tool ${step.tool}, which the agent.yaml of ${owner.agent} does not declare`
  }
  if (declared !== step.access) {
    return `its plan gives the tool ${step.tool} ${step.access} access, and the agent.yaml of ${owner.agent} declares ${declared}`
  }
  return connectionWhy(step, owner)
}

function subOwner(project: Project, agent: string): Owner | undefined {
  if (!project.agents.includes(agent)) return undefined
  return { agent, manifest: project.manifest(agent) }
}

function innerWhy(project: Project, step: Step, owner: Owner): string | undefined {
  if ('steps' in step && Array.isArray(step.steps)) {
    const why = stepsWhy(project, step.steps, owner)
    if (why !== undefined) return why
  }
  if (step.orUse !== undefined) {
    const why = stepsWhy(project, [step.orUse], owner)
    if (why !== undefined) return why
  }
  if (step.kind !== 'agent') return undefined
  const sub = subOwner(project, step.plan.agent)
  if (sub === undefined)
    return `its plan holds the sub-agent ${step.plan.agent}, which the project does not have`
  return stepsWhy(project, step.plan.steps, sub)
}

function stepsWhy(project: Project, steps: readonly Step[], owner: Owner): string | undefined {
  for (const step of steps) {
    const why = toolWhy(step, owner) ?? innerWhy(project, step, owner)
    if (why !== undefined) return why
  }
  return undefined
}

/**
 * Checks the plan the compile child answered against what this process holds itself: the plan is
 * for the agent asked, and every tool in it, a sub-agent's included, is declared in its agent's
 * agent.yaml at that access and granted its connection. The agent's code wrote the answer, so a
 * plan that fails here was forged and stops the build.
 */
export function recheckPlan(
  plan: Plan,
  project: Project,
  request: { agent: string; subject: string },
): void {
  const { agent, subject } = request
  if (plan.agent !== agent) {
    throw evaluatorStopped(
      subject,
      `its plan is for ${plan.agent}, and the build asked for ${agent}`,
    )
  }
  const why = stepsWhy(project, plan.steps, { agent, manifest: project.manifest(agent) })
  if (why !== undefined) throw evaluatorStopped(subject, why)
}
