import type { Connections, ConnectorTools, PinnedTools } from '@baori/contract'

import { agentTools } from './agent/agent-tools.js'
import { capped, mcpTools, toolsTable } from './compile-tools.js'
import { mcpConnections } from './mcp/check-pins.js'
import { readPin } from './mcp/pin-file.js'
import { describedTools } from './openapi/tools.js'
import { packageTools } from './package/package-tools.js'
import { connectorPackages } from './package/registry.js'
import { mcpPackagesOf, withPackageClasses } from './package/package-mcp.js'
import { packagePin } from './package/package-mcp-pins.js'

const toStderr = (line: string): void => {
  process.stderr.write(`${line}\n`)
}

/**
 * The connector tools as the committed files give them, with no server asked: the pinned tools of
 * each mcp connection that has a pin, the operations of each openapi connection's description and the tools of each connector package. A compile outside baori build works from this.
 * warn gets each line about an outside tool left out, or kept with a pattern unenforced; standard error unless given.
 */
export function committedTools(
  root: string,
  connections: Connections,
  warn: (line: string) => void = toStderr,
): ConnectorTools {
  const packages = connectorPackages(root)
  const backed = mcpPackagesOf(connections, packages)
  const seeded = (connection: string): PinnedTools | undefined => {
    const pack = backed.get(connection)
    return pack === undefined ? undefined : packagePin(pack, connection)
  }
  const pins = mcpConnections(connections)
    .map((connection) => readPin(root, connection) ?? seeded(connection))
    .filter((pin): pin is PinnedTools => pin !== undefined)
  return toolsTable(
    capped(withPackageClasses(mcpTools(connections, pins), connections, packages), warn),
    capped(describedTools(root, connections), warn),
    packageTools(connections, packages),
    agentTools(connections),
  )
}
