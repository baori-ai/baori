import { readFileSync } from 'node:fs'
import { join } from 'node:path'

import {
  checkPinned,
  checkRecorded,
  recordedFormat,
  type Connection,
  type ConnectorTool,
  type Connections,
  type RecordedAnswers,
} from '@baori/contract'

import { connectorBlockBad } from '../../errors/connectors/packages.js'
import type { ToolEntries } from '../compile-tools.js'
import type { Listing } from '../mcp/pin-file.js'
import { classed } from './package-tools.js'
import type { ConnectorPackage } from './registry.js'

type Mcp = NonNullable<ConnectorPackage['block']['mcp']>

function mcpOf(pack: ConnectorPackage): Mcp {
  const { mcp } = pack.block
  if (mcp === undefined) throw connectorBlockBad(pack.name, 'it names no MCP server')
  return mcp
}

/** The setting that marks an mcp connection as backed by a connector package, by its package name. */
const packageSetting = 'package'

/**
 * A connection to a package backed by a vendor MCP server, as an mcp connection: the server's
 * address, the package's read list, the package's hosts and the server's host, and its key read
 * through env() as the token.
 */
export function mcpPackageConnection(
  connection: Connection,
  pack: ConnectorPackage,
  signIn: Pick<Connection, 'signIn' | 'endUser'> = {},
): Connection {
  const mcp = mcpOf(pack)
  const hosts = [...pack.block.hosts, new URL(mcp.url).hostname]
  const env =
    signIn.signIn === undefined
      ? connection.env.map((read) =>
          read.setting === 'key' ? { ...read, setting: 'token' } : read,
        )
      : connection.env
  const read = [...(mcp.read ?? [])].sort()
  return {
    ...connection,
    driver: 'mcp',
    settings: { url: mcp.url, read, [packageSetting]: pack.name },
    env,
    hosts: [...new Set(hosts)].sort(),
    ...signIn,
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

/**
 * The tools of package-backed mcp connections with the data class of each field the package's mcp
 * block names, set on the field in the input and output schemas. Every other tool is left as it is.
 */
export function withPackageClasses(
  entries: ToolEntries,
  connections: Connections,
  packages: readonly ConnectorPackage[],
): ToolEntries {
  const backed = mcpPackagesOf(connections, packages)
  return entries.map(([name, tool]) => {
    const fields = backed.get(tool.connection)?.block.mcp?.tools?.[
      name.slice(tool.connection.length + 1)
    ]?.fields
    if (fields === undefined) return [name, tool]
    const input = classed(tool.input, fields) as ConnectorTool['input']
    const output = classed(tool.output, fields) as ConnectorTool['output']
    return [name, { ...tool, input, output }]
  })
}
