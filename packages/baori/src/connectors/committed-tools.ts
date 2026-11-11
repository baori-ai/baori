import type { Connections, ConnectorTools, PinnedTools } from '@baori/contract'

import { mcpTools, toolsTable } from './compile-tools.js'
import { mcpConnections } from './mcp/check-pins.js'
import { readPin } from './mcp/pin-file.js'
import { describedTools } from './openapi/tools.js'

/**
 * The connector tools as the committed files give them, with no server asked: the pinned tools of
 * each mcp connection that has a pin, and the operations of each openapi connection's description. A compile outside baori build works from this.
 */
export function committedTools(root: string, connections: Connections): ConnectorTools {
  const pins = mcpConnections(connections)
    .map((connection) => readPin(root, connection))
    .filter((pin): pin is PinnedTools => pin !== undefined)
  return toolsTable(mcpTools(connections, pins), describedTools(root, connections))
}
