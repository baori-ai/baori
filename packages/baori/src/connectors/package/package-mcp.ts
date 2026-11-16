import { readFileSync } from 'node:fs'
import { join } from 'node:path'

import {
  checkPinned,
  checkRecorded,
  recordedFormat,
  type Connection,
  type Connections,
  type RecordedAnswers,
} from '@baori/contract'

import { connectorBlockBad } from '../../errors/connectors/packages.js'
import type { Listing } from '../mcp/pin-file.js'
import type { ConnectorPackage } from './registry.js'

type Mcp = NonNullable<ConnectorPackage['block']['mcp']>

function mcpOf(pack: ConnectorPackage): Mcp {
  const { mcp } = pack.block
  if (mcp === undefined) throw connectorBlockBad(pack.name, 'it names no MCP server')
  return mcp
}

/** The setting that marks an mcp connection as backed by a connector package, by its package name. */
export const packageSetting = 'package'

/**
 * A connection to a package backed by a vendor MCP server, as an mcp connection: the server's
 * address, the package's read list, the package's hosts and the server's host, and its key read
 * through env() as the token.
 */
export function mcpPackageConnection(connection: Connection, pack: ConnectorPackage): Connection {
  const mcp = mcpOf(pack)
  const hosts = [...pack.block.hosts, new URL(mcp.url).hostname]
  const env = connection.env.map((read) =>
    read.setting === 'key' ? { ...read, setting: 'token' } : read,
  )
  const read = [...(mcp.read ?? [])].sort()
  return {
    ...connection,
    driver: 'mcp',
    settings: { url: mcp.url, read, [packageSetting]: pack.name },
    env,
    hosts: [...new Set(hosts)].sort(),
  }
}

function readJson(pack: ConnectorPackage, file: string): unknown {
  try {
    return JSON.parse(readFileSync(join(pack.folder, file), 'utf8'))
  } catch {
    return undefined
  }
}

/** The tool list a package ships, as a server would list it: what its first pin is made from. */
export function packageListing(pack: ConnectorPackage): Listing {
  const mcp = mcpOf(pack)
  const pin = checkPinned(readJson(pack, mcp.pinned))
  if (!pin.ok) throw connectorBlockBad(pack.name, `its pinned list ${mcp.pinned} cannot be read`)
  const tools = pin.value.tools.map(({ name, description, input, output }) => ({
    name,
    description,
    inputSchema: input,
    ...(output !== undefined && { outputSchema: output }),
  }))
  return { protocol: pin.value.protocol, tools }
}

/** The recorded answers a package ships, as the answers of one connection of a project. */
export function packageAnswers(pack: ConnectorPackage, connection: string): RecordedAnswers {
  const mcp = mcpOf(pack)
  const answers = checkRecorded(readJson(pack, mcp.answers))
  const calls = answers.ok ? answers.value.calls : []
  return { format: recordedFormat, connection, calls }
}

/** The package behind each package-backed mcp connection, by connection. */
export function mcpPackagesOf(
  connections: Connections,
  packages: readonly ConnectorPackage[],
): Map<string, ConnectorPackage> {
  const found = new Map<string, ConnectorPackage>()
  for (const [name, { driver, settings }] of Object.entries(connections.connections)) {
    const pack = packages.find((one) => one.name === settings[packageSetting])
    if (driver === 'mcp' && pack?.block.mcp !== undefined) found.set(name, pack)
  }
  return found
}
