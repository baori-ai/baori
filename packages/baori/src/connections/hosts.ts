import { badHost, noHosts } from '../errors/config/connections.js'

const HOST = /^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]*[a-z0-9])?)*$/u
const DEFAULT_PORT = /:(?:443|80)$/u

/** A connection's place, for the sentences. */
export interface Owner {
  readonly file: string
  readonly connection: string
}

function normalised(owner: Owner, host: unknown): string {
  if (typeof host !== 'string') throw badHost(owner.file, owner.connection, String(host))
  const name = host.trim().toLowerCase().replace(DEFAULT_PORT, '').replace(/\.$/u, '')
  if (!HOST.test(name)) throw badHost(owner.file, owner.connection, host)
  return name
}

/** The hosts of an http connection, normalised for case, a trailing dot and a default port, sorted. */
export function hostsOf(owner: Owner, hosts: unknown): string[] {
  if (!Array.isArray(hosts) || hosts.length === 0) throw noHosts(owner.file, owner.connection)
  return [...new Set(hosts.map((host: unknown) => normalised(owner, host)))].sort()
}
