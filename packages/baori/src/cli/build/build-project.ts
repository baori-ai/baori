import { walkPlan, type Plan } from '@baori/contract'

import { compileWithWarnings } from '../../compile/compile-agent.js'
import type { CompileWarning } from '../../compile/unused.js'
import { noAgents } from '../../errors/cli.js'
import { loadProject, type Project } from '../../project/load-project.js'
import { ensureIgnored } from './gitignore.js'
import { plansFolder, writePlans } from './plans-folder.js'

/** One agent's line of the summary. */
export interface BuiltAgent {
  readonly name: string
  readonly module: string | null
  readonly steps: number
  readonly warnings: readonly CompileWarning[]
  readonly plan: string
}

/** What a build did: the summary, and what dev goes on with. */
export interface Built {
  readonly project: Project
  readonly agents: readonly BuiltAgent[]
  readonly plans: readonly Plan[]
}

function stepsIn(plan: Plan): number {
  let count = 0
  walkPlan(plan, () => {
    count += 1
  })
  return count
}

/** The agents to build, looked up in the layout before any path is built. */
function targetsOf(project: Project, agent: string | undefined): readonly string[] {
  if (agent === undefined) {
    if (project.agents.length === 0) throw noAgents(project.root.split('/').at(-1) ?? '')
    return project.agents
  }
  project.manifestFile(agent)
  return [agent]
}

/** Compiles every target first and writes only when all pass, so one failure leaves the folder as it was. */
export async function buildProject(root: string, agent?: string): Promise<Built> {
  const project = await loadProject(root)
  const compiled = []
  for (const name of targetsOf(project, agent)) {
    compiled.push({ name, ...(await compileWithWarnings({ root, agent: name })) })
  }
  const plans = compiled.map(({ name, plan }) => ({ agent: name, plan }))
  writePlans(project.root, { plans, whole: agent === undefined })
  ensureIgnored(project.root)
  return {
    project,
    plans: compiled.map(({ plan }) => plan),
    agents: compiled.map(({ name, plan, warnings }) => ({
      name,
      module: project.moduleOf(name) ?? null,
      steps: stepsIn(plan),
      warnings,
      plan: `${plansFolder}/${name}.json`,
    })),
  }
}
