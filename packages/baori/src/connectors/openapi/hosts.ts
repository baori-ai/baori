import { isIP } from 'node:net'

import type { Connections } from '@baori/contract'

import { specNoHosts } from '../../errors/connectors/operations.js'
import { visible } from '../../errors/connectors/names.js'
import { readSpec, type ApiSpec } from './read-spec.js'
import { isObject } from './schema.js'
import { openapiConnections } from './tools.js'

/** What the servers of a description give: the hosts, and each address that gives none with why. */
export interface ServerHosts {
  readonly hosts: readonly string[]
  readonly unusable: readonly (readonly [string, string])[]
}

function whyNot(address: string): string | undefined {
  if (address.includes('{')) return 'it holds a variable'
  if (!URL.canParse(address)) return 'it is a relative address'
  const { protocol, hostname } = new URL(address)
  const name = hostname.replace(/^\[|\]$/gu, '')
  if (isIP(name) !== 0 || name === 'localhost' || name.endsWith('.localhost')) {
    return 'it is an address by number or localhost'
  }
  return protocol === 'https:' ? undefined : 'it is not an https address'
}

/** The hosts the servers of a description name. An address that names no usable host is kept apart. */
export function serverHosts(spec: ApiSpec): ServerHosts {
  const servers = spec.whole(spec.document.servers)
  const addresses = (Array.isArray(servers) ? (servers as unknown[]) : [])
    .map((server) => (isObject(server) ? server.url : undefined))
    .filter((url): url is string => typeof url === 'string')
  const unusable = addresses.flatMap((address): (readonly [string, string])[] => {
    const why = whyNot(address)
    return why === undefined ? [] : [[address, why]]
  })
  const usable = addresses.filter((address) => whyNot(address) === undefined)
  const hosts = usable.map((address) => new URL(address).hostname.toLowerCase().replace(/\.$/u, ''))
  return { hosts: [...new Set(hosts)].sort(), unusable }
}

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
    const hosts = [...new Set([...listed, ...serverHosts(specOf(root, connections, name)).hosts])]
    if (hosts.length === 0) throw specNoHosts(name)
    return [name, { ...connection, hosts: hosts.sort() }] as const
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
