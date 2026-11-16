import type { Connections, ConnectorTools, PinnedTools } from '@baori/contract'

import { capped, mcpTools, toolsTable } from './compile-tools.js'
import { mcpConnections } from './mcp/check-pins.js'
import { readPin } from './mcp/pin-file.js'
import { describedTools } from './openapi/tools.js'
import { packageTools } from './package/package-tools.js'
import { connectorPackages } from './package/registry.js'

/**
 * The connector tools as the committed files give them, with no server asked: the pinned tools of
 * each mcp connection that has a pin, the operations of each openapi connection's description and the tools of each connector package. A compile outside baori build works from this.
 */
export function committedTools(root: string, connections: Connections): ConnectorTools {
  const pins = mcpConnections(connections)
    .map((connection) => readPin(root, connection))
    .filter((pin): pin is PinnedTools => pin !== undefined)
  return toolsTable(
    capped(mcpTools(connections, pins)),
    capped(describedTools(root, connections)),
    packageTools(connections, connectorPackages(root)),
  )
}
