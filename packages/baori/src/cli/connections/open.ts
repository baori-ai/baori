import { loadProject } from '../../project/load-project.js'
import { runConfig } from '../../compile/config/run-config.js'
import { commandEnvironment } from '../../config.js'
import type { Reaching } from '../../connectors/mcp/accept.js'
import { openReach, keysOf, type Reach } from '../../connectors/mcp/reach.js'
import type { Listing } from '../../connectors/mcp/pin-file.js'
import { packageReads } from '../../connectors/package/package-mcp-pins.js'
import { mcpPackagesOf, packageListing } from '../../connectors/package/package-mcp.js'
import { environmentKeys } from '../../config.js'
import { connectorPackages } from '../../connectors/package/registry.js'
import { marksOf } from '../build/connectors.js'
import { pinnedIgnoredNotice } from '../build/gitignore.js'
import type { GuardBuild } from '../guard-process.js'
import type { Io } from '../io.js'

/** What a connections command works with: the pin check and the way to the servers. */
export interface Opened {
  readonly run: Reaching
  readonly reach: Reach
}

/**
 * Reads config/ and opens the way to the project's MCP servers for one connections command. The
 * diff is printed with everything else the command says. It writes nothing.
 */
export async function openConnections(
  io: Io,
  buildGuard: (build: GuardBuild) => Promise<string>,
): Promise<Opened> {
  const root = io.cwd
  const { connections } = await runConfig(root)
  const project = await loadProject(root, connections)
  const environment = commandEnvironment()
  const reach = openReach(root, connections, { buildGuard, environment })
  for (const line of pinnedIgnoredNotice(root)) io.err(line)
  const packages = connectorPackages(root)
  const backed = mcpPackagesOf(connections, packages)
  const set = environmentKeys(root, environment)
  const list = (connection: string): Promise<Listing> => {
    const pack = backed.get(connection)
    const keyless = keysOf(connections, connection).some((key) => !set.has(key))
    return pack !== undefined && keyless
      ? Promise.resolve(packageListing(pack))
      : reach.list(connection)
  }
  const run = {
    root,
    connections,
    environment,
    say: io.out,
    warn: io.out,
    marks: (connection: string) => marksOf(project, connections, connection),
    list,
    readOf: packageReads(connections, packages),
  }
  return { run, reach }
}
