import type { AgentManifest, Connections, ConnectorTools } from '@baori/contract'

import { connectorGrantUnknown } from '../errors/connectors/grants.js'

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
    if (!stray) continue
    const known = Object.keys(tools.tools).filter((one) => one.startsWith(`${connection}/`))
    const { agent, file: manifest } = granting
    throw connectorGrantUnknown({ agent, manifest, name, connection, known })
  }
}
