import type { Connections } from '@baori/contract'

import { specNoHosts } from '../../errors/connectors/operations.js'
import { visible } from '../../errors/connectors/names.js'
import { readSpec, type ApiSpec } from './read-spec.js'
import { serverHosts, serverOf } from './servers.js'
import { openapiConnections } from './tools.js'

const specOf = (root: string, connections: Connections, name: string): ApiSpec =>
  readSpec(root, name, connections.connections[name]?.settings.spec)

/**
 * The connections with the hosts of each openapi connection filled in: the hosts of its
 * description's servers and its own hosts line, for that connection only. One with no host at all
 * stops the build.
 */
export function withSpecHosts(root: string, connections: Connections): Connections {
  const filled = openapiConnections(connections).map((name) => {
    const connection = connections.connections[name]
    const listed = connection?.hosts ?? []
    const spec = specOf(root, connections, name)
    const hosts = [...new Set([...listed, ...serverHosts(spec).hosts])]
    if (hosts.length === 0) throw specNoHosts(name)
    const server = serverOf(spec)
    return [
      name,
      { ...connection, hosts: hosts.sort(), ...(server !== undefined && { server }) },
    ] as const
  })
  if (filled.length === 0) return connections
  const all = { ...connections.connections, ...Object.fromEntries(filled) }
  return { ...connections, connections: all } as Connections
}

/** One line for each server address of a description that gives no host, for the build to say. */
export function hostNotices(root: string, connections: Connections): string[] {
  return openapiConnections(connections).flatMap((name) => {
    const spec = specOf(root, connections, name)
    return serverHosts(spec).unusable.map(
      ([address, why]) =>
        `${name}: the server address ${visible(address)} in ${spec.file} gives no host, because ` +
        `${why}. The hosts of ${name} come from its hosts line in config/connections.ts.`,
    )
  })
}
