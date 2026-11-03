import { walkPlan, type Plan } from '@baori/contract'

import { connectionTool } from '../errors/declarations.js'
import type { BaoriConfig, Connection } from './define-config.js'
import type { Project } from './load-project.js'

/** The connection that lists a tool, by name. */
export function connectionOf(config: BaoriConfig, tool: string): [string, Connection] | undefined {
  return Object.entries(config.connections ?? {}).find(([, connection]) =>
    connection.tools.includes(tool),
  )
}

/** Refuses a connection that lists a tool no class defines. */
export function checkConnections(project: Project, plan: Plan): void {
  const used = new Set(project.toolFiles)
  walkPlan(plan, (step) => {
    if (step.kind === 'tool') used.add(step.tool)
  })
  for (const [name, connection] of Object.entries(project.config.connections ?? {})) {
    const unknown = connection.tools.find((tool) => !used.has(tool))
    if (unknown !== undefined) throw connectionTool(name, unknown)
  }
}
