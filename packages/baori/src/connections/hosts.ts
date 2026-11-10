import { badAddress, badHost, insecureAddress, noHosts } from '../errors/config/connections.js'
import type { Driver } from './drivers.js'

const HOST = /^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]*[a-z0-9])?)*$/u
const DEFAULT_PORT = /:(?:443|80)$/u
const LOOPBACK = /^(?:localhost|127(?:\.\d{1,3}){3})$/u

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

function parsed(owner: Owner, setting: string, address: unknown): URL {
  if (typeof address !== 'string' || !URL.canParse(address)) throw badAddress(owner, setting)
  return new URL(address)
}

function addressHost(owner: Owner, setting: string, address: unknown): string {
  const { protocol, hostname } = parsed(owner, setting, address)
  const local = protocol === 'http:' && LOOPBACK.test(hostname)
  if (protocol !== 'https:' && !local) throw insecureAddress(owner, setting)
  return normalised(owner, hostname)
}

/** What a connection states about where it reaches: its hosts line and its other settings. */
export interface Stated {
  readonly hosts: unknown
  readonly settings: Readonly<Record<string, unknown>>
}

/**
 * Every host a connection may reach: its hosts line and the host of its server address. The line
 * may be absent when the address or an API description gives hosts.
 */
export function connectionHosts(owner: Owner, driver: Driver, stated: Stated): string[] {
  const { address, described } = driver
  const derived =
    address === undefined ? [] : [addressHost(owner, address, stated.settings[address])]
  const optional = address !== undefined || described !== undefined
  const listed = stated.hosts === undefined && optional ? [] : hostsOf(owner, stated.hosts)
  return [...new Set([...listed, ...derived])].sort()
}
