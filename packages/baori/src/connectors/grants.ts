import type { AgentManifest, Connections, ConnectorTools } from '@baori/contract'

import {
  connectorBuiltinCustomer,
  connectorGrantSourceOnly,
  connectorGrantUnknown,
} from '../errors/connectors/grants.js'

/** An agent's grants: its name, its agent.yaml and where that file is. */
export interface Granting {
  readonly agent: string
  readonly file: string
  readonly manifest: AgentManifest
}

/**
 * Stops when agent.yaml grants a tool of a connection that the connection does not have: a typing
 * mistake, or a tool that an accepted change removed from the pinned list.
 */
export function checkConnectorGrants(
  granting: Granting,
  connections: Connections,
  tools: ConnectorTools,
): void {
  for (const name of Object.keys(granting.manifest.tools ?? {})) {
    const [connection = '', tool] = name.split('/')
    const stray =
      tool !== undefined &&
      connections.connections[connection] !== undefined &&
      tools.tools[name] === undefined
    if (!stray) {
      checkSourceOnly(granting, connections, name)
      continue
    }
    const known = Object.keys(tools.tools).filter((one) => one.startsWith(`${connection}/`))
    const { agent, file: manifest } = granting
    throw connectorGrantUnknown({ agent, manifest, name, connection, known })
  }
}

/** The tools a connection's source block names: a knowledge sync calls them, never an agent grant. */
function sourceTools(source: Connections['connections'][string]['source']): readonly string[] {
  if (source === undefined) return []
  return [
    source.changes.tool,
    source.read.tool,
    ...(source.read.export ? [source.read.export.tool] : []),
    ...(source.search ? [source.search.tool] : []),
  ]
}

/** Stops when agent.yaml grants a tool the connection's source block names: the guard never calls it live for an agent. */
function checkSourceOnly(granting: Granting, connections: Connections, name: string): void {
  const [connection = '', tool = ''] = name.split('/')
  if (!sourceTools(connections.connections[connection]?.source).includes(tool)) return
  throw connectorGrantSourceOnly(granting.agent, granting.file, name)
}

/** The name and driver of the built-in connection the guard serves in-process. */
const BUILT_IN = 'baori'

/**
 * Stops when a customer agent, one the project wrote rather than an installed module's, grants a
 * tool of the built-in baori connection: those tools are Momo's and the Brain's only.
 */
export function checkBuiltInGrants(
  granting: Granting,
  connections: Connections,
  moduleAgents: ReadonlySet<string> = new Set(),
): void {
  if (moduleAgents.has(granting.agent)) return
  for (const name of Object.keys(granting.manifest.tools ?? {})) {
    const [connection = ''] = name.split('/')
    const driver = connections.connections[connection]?.driver
    if (connection === BUILT_IN || driver === BUILT_IN)
      throw connectorBuiltinCustomer(granting.agent, granting.file, name)
  }
}
