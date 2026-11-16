import type { Connections, PinnedTools } from '@baori/contract'

import { environmentKeys, type Environment } from '../../config.js'
import { pinChanged } from '../../errors/connectors/mcp.js'
import { diffLines, diffPins, type Marks } from '../mcp/pin-diff.js'
import { pinOf, readPin, writePin } from '../mcp/pin-file.js'
import { keysOf } from '../mcp/reach.js'
import { readAnswers, writeAnswers } from '../recorded.js'
import { mcpPackagesOf, packageAnswers, packageListing } from './package-mcp.js'
import type { ConnectorPackage } from './registry.js'

/** What seeding the pins of package-backed connections needs: where, what it may say, and the keys. */
export interface Seeding {
  readonly root: string
  readonly connections: Connections
  readonly packages: readonly ConnectorPackage[]
  readonly environment: Environment
  readonly marks: (connection: string) => Marks
  readonly say: (line: string) => void
  readonly warn: (line: string) => void
}

/** The pin a package ships, for one connection of a project, with the tools it marks read. */
export function packagePin(pack: ConnectorPackage, connection: string): PinnedTools {
  const read = [...(pack.block.mcp?.read ?? [])].sort()
  return { ...pinOf(connection, packageListing(pack)), read }
}

const keyless = (run: Seeding, connection: string): boolean => {
  const set = environmentKeys(run.root, run.environment)
  return keysOf(run.connections, connection).some((key) => !set.has(key))
}

function seedOne(run: Seeding, connection: string, pack: ConnectorPackage): void {
  const seed = packagePin(pack, connection)
  const pinned = readPin(run.root, connection)
  if (pinned === undefined) {
    const file = writePin(run.root, seed)
    if (readAnswers(run.root, connection) === undefined) {
      writeAnswers(run.root, packageAnswers(pack, connection))
    }
    run.say(
      `${connection}: pinned ${String(seed.tools.length)} tools from ${pack.name} in ${file}. Commit it.`,
    )
    return
  }
  if (!keyless(run, connection)) return
  const changes = diffPins(pinned, seed)
  if (changes.length === 0) return
  for (const line of diffLines(connection, changes, run.marks(connection))) run.warn(line)
  throw pinChanged(connection, changes.length)
}

/**
 * The first build of a connection to a package backed by a vendor MCP server writes its pin and
 * recorded answers from the package. A later build that cannot ask the server compares the pin
 * with the package's, and a tool that changed there stops the build until it is accepted.
 */
export function seedPackagePins(run: Seeding): void {
  for (const [connection, pack] of mcpPackagesOf(run.connections, run.packages)) {
    seedOne(run, connection, pack)
  }
}

/** The tools each package-backed connection's package marks read, by connection. */
export function packageReads(
  connections: Connections,
  packages: readonly ConnectorPackage[],
): (connection: string) => readonly string[] | undefined {
  const backed = mcpPackagesOf(connections, packages)
  return (connection) => {
    const pack = backed.get(connection)
    return pack === undefined ? undefined : (pack.block.mcp?.read ?? [])
  }
}
