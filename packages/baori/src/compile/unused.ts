import { walkPlan, type Plan, type Step } from '@baori/contract'

import type { Project } from '../project/load-project.js'
import { unusedStoreGrants } from './memory/grants.js'

/** One thing the compiler wants a person to see, which stops nothing. */
export interface CompileWarning {
  readonly file: string
  readonly message: string
}

const sections = ['tools', 'steps', 'agents'] as const
type Section = (typeof sections)[number]

/** The connector read tool a loop reads its items from, which the loop uses as a tool step does. */
function loopSource(step: Step): string | undefined {
  return (step.kind === 'each' || step.kind === 'reduce') && typeof step.tool === 'string'
    ? step.tool
    : undefined
}

function usesOf(plan: Plan): Record<Section, Set<string>> {
  const uses = { tools: new Set<string>(), steps: new Set<string>(), agents: new Set<string>() }
  walkPlan(plan, (step) => {
    if (step.kind === 'tool') uses.tools.add(step.tool)
    const source = loopSource(step)
    if (source !== undefined) uses.tools.add(source)
    if (step.kind === 'ai') uses.steps.add(step.step)
    if (step.kind === 'agent') uses.agents.add(step.agent)
  })
  return uses
}

function declaredIn(project: Project, agent: string, section: Section): readonly string[] {
  const manifest = project.manifest(agent)
  if (section === 'agents') return (manifest.agents ?? []).map((entry) => entry.split('@')[0] ?? '')
  return Object.keys(manifest[section] ?? {})
}

/** The grants the agent's own tool steps use; a sub-agent runs on its own grants. */
function grantsUsed(steps: readonly Step[], used = new Set<string>()): Set<string> {
  for (const step of steps) {
    if (step.kind === 'tool' && step.connection !== undefined) {
      used.add(`${step.connection}:${step.access}`)
    }
    const source = loopSource(step)
    if (source !== undefined) used.add(`${source.split('/')[0] ?? ''}:read`)
    if ('steps' in step && Array.isArray(step.steps)) grantsUsed(step.steps, used)
    if (step.orUse !== undefined) grantsUsed([step.orUse], used)
  }
  return used
}

/** A read grant of a model connection is used by any AI step: the guard calls the model through it. */
function modelGrantUsed(project: Project, plan: Plan, grant: string): boolean {
  const [name = '', access] = grant.split(':')
  const driver = project.connections.connections[name]?.driver
  if (access !== 'read' || driver === undefined || builtInDrivers.includes(driver)) return false
  return plan.steps.some(function isAi(step: Step): boolean {
    return (
      step.kind === 'ai' || ('steps' in step && Array.isArray(step.steps) && step.steps.some(isAi))
    )
  })
}

const builtInDrivers = ['fakes', 'http', 'mcp', 'openapi']

function unusedGrants(project: Project, agent: string, plan: Plan): CompileWarning[] {
  const used = grantsUsed(plan.steps)
  const file = project.manifestFile(agent)
  return (project.manifest(agent).connections ?? [])
    .filter((grant) => !used.has(grant) && !modelGrantUsed(project, plan, grant))
    .map((grant) => ({
      file,
      message: `${file} grants ${grant} under connections:, and no tool of the ${agent} plan uses it. Use it from a tool, or remove it.`,
    }))
}

/** What agent.yaml declares and the plan never uses, an inlined sub-agent's steps counted as used. */
export function unusedDeclarations(project: Project, agent: string, plan: Plan): CompileWarning[] {
  const uses = usesOf(plan)
  const file = project.manifestFile(agent)
  const declared = sections.flatMap((section) =>
    declaredIn(project, agent, section)
      .filter((name) => !uses[section].has(name))
      .map((name) => ({
        file,
        message: `${file} declares ${name} under ${section}:, and the ${agent} plan never uses it. Use it in the flow, or remove it.`,
      })),
  )
  return [
    ...declared,
    ...unusedGrants(project, agent, plan),
    ...unusedStoreGrants(project, agent, plan),
  ]
}
