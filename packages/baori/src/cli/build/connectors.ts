import type { Connections, ConnectorTools, PinnedTools } from '@baori/contract'

import { commandEnvironment, type Environment } from '../../config.js'
import { agentTools } from '../../connectors/agent/agent-tools.js'
import { builtinTools } from '../../connectors/builtin/builtin-tools.js'
import { capped, mcpTools, toolsTable } from '../../connectors/compile-tools.js'
import { checkPins, mcpConnections } from '../../connectors/mcp/check-pins.js'
import type { Marks } from '../../connectors/mcp/pin-diff.js'
import { openReach } from '../../connectors/mcp/reach.js'
import { describedTools } from '../../connectors/openapi/tools.js'
import { packageTools } from '../../connectors/package/package-tools.js'
import { connectorPackages } from '../../connectors/package/registry.js'
import { packageReads, seedPackagePins } from '../../connectors/package/package-mcp-pins.js'
import { withPackageClasses } from '../../connectors/package/package-mcp.js'
import type { Project } from '../../project/load-project.js'
import type { GuardBuild } from '../guard-process.js'
import { pinnedIgnoredNotice } from './gitignore.js'

/** What a build takes from the command that runs it: its writers and how it reaches a server. */
export interface BuildSeams {
  readonly say?: (line: string) => void
  readonly warn?: (line: string) => void
  readonly environment?: Environment
  /** How the guard's binary is made. Given by baori build only; without it no server is contacted. */
  readonly buildGuard?: (build: GuardBuild) => Promise<string>
}

const quiet = (): void => undefined

function grantedOf(project: Project, connection: string): Set<string> {
  const prefix = `${connection}/`
  const granted = new Set<string>()
  for (const agent of project.agents) {
    for (const tool of Object.keys(project.manifest(agent).tools ?? {})) {
      if (tool.startsWith(prefix)) granted.add(tool.slice(prefix.length))
    }
  }
  return granted
}

/** The tools of a connection a change matters most for: marked read, or granted to an agent. */
export function marksOf(project: Project, connections: Connections, connection: string): Marks {
  const read = connections.connections[connection]?.settings.read
  return {
    read: new Set(Array.isArray(read) ? (read as string[]) : []),
    granted: grantedOf(project, connection),
  }
}

/** Every connector tool of the project: the pinned tools of its mcp connections the operations of its API descriptions and the tools of its connector packages. */
export async function projectTools(
  project: Project,
  connections: Connections,
  seams: BuildSeams,
): Promise<ConnectorTools> {
  const pins = await projectPins(project, connections, seams)
  const described = describedTools(project.root, connections)
  const packages = connectorPackages(project.root)
  const packaged = packageTools(connections, packages)
  const { warn = quiet } = seams
  const pinned = withPackageClasses(mcpTools(connections, pins.values()), connections, packages)
  return toolsTable(
    capped(pinned, warn),
    capped(described, warn),
    packaged,
    agentTools(connections),
    builtinTools(project.root, connections, project.config.modules ?? []),
  )
}

/** The pins of the project's mcp connections, checked against their servers when the build may. */
async function projectPins(
  project: Project,
  connections: Connections,
  seams: BuildSeams,
): Promise<Map<string, PinnedTools>> {
  if (mcpConnections(connections).length === 0) return new Map()
  const { root } = project
  const { say = quiet, warn = quiet, environment = commandEnvironment(), buildGuard } = seams
  for (const line of pinnedIgnoredNotice(root)) warn(line)
  const packages = connectorPackages(root)
  const marks = (connection: string): Marks => marksOf(project, connections, connection)
  seedPackagePins({ root, connections, packages, environment, marks, say, warn })
  const reach =
    buildGuard === undefined ? undefined : openReach(root, connections, { buildGuard, environment })
  try {
    return await checkPins({
      root,
      connections,
      environment,
      say,
      warn,
      marks,
      readOf: packageReads(connections, packages),
      ...(reach && { list: reach.list }),
    })
  } finally {
    reach?.close()
  }
}
