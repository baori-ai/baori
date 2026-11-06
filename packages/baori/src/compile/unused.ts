import { walkPlan, type Plan } from '@baori/contract'

import type { Project } from '../project/load-project.js'

/** One thing the compiler wants a person to see, which stops nothing. */
export interface CompileWarning {
  readonly file: string
  readonly message: string
}

const sections = ['tools', 'steps', 'agents'] as const
type Section = (typeof sections)[number]

function usesOf(plan: Plan): Record<Section, Set<string>> {
  const uses = { tools: new Set<string>(), steps: new Set<string>(), agents: new Set<string>() }
  walkPlan(plan, (step) => {
    if (step.kind === 'tool') uses.tools.add(step.tool)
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

/** What agent.yaml declares and the plan never uses, an inlined sub-agent's steps counted as used. */
export function unusedDeclarations(project: Project, agent: string, plan: Plan): CompileWarning[] {
  const uses = usesOf(plan)
  const file = project.manifestFile(agent)
  return sections.flatMap((section) =>
    declaredIn(project, agent, section)
      .filter((name) => !uses[section].has(name))
      .map((name) => ({
        file,
        message: `${file} declares ${name} under ${section}:, and the ${agent} plan never uses it. Use it in the flow, or remove it.`,
      })),
  )
}
