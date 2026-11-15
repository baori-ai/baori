import { isIP } from 'node:net'

import type { ApiSpec } from './read-spec.js'
import { isObject } from './schema.js'

/** What the servers of a description give: the hosts, and each address that gives none with why. */
export interface ServerHosts {
  readonly hosts: readonly string[]
  readonly unusable: readonly (readonly [string, string])[]
}

/** Why a server address names no host the guard may call, or nothing when it names one. */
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

/** The server addresses a description lists, in its order. */
function addressesOf(spec: ApiSpec): string[] {
  const servers = spec.whole(spec.document.servers)
  return (Array.isArray(servers) ? (servers as unknown[]) : [])
    .map((server) => (isObject(server) ? server.url : undefined))
    .filter((url): url is string => typeof url === 'string')
}

/** The hosts the servers of a description name. An address that names no usable host is kept apart. */
export function serverHosts(spec: ApiSpec): ServerHosts {
  const addresses = addressesOf(spec)
  const unusable = addresses.flatMap((address): (readonly [string, string])[] => {
    const why = whyNot(address)
    return why === undefined ? [] : [[address, why]]
  })
  const usable = addresses.filter((address) => whyNot(address) === undefined)
  const hosts = usable.map((address) => new URL(address).hostname.toLowerCase().replace(/\.$/u, ''))
  return { hosts: [...new Set(hosts)].sort(), unusable }
}

/**
 * The address the guard calls a description's operations at: its first usable https server, with
 * {site} filled from the connection's site when its package serves each customer from their own host.
 */
export function serverOf(spec: ApiSpec, site?: string): string | undefined {
  const sited = addressesOf(spec).map((one) =>
    site === undefined ? one : one.replaceAll('{site}', site),
  )
  const address = sited.find((one) => whyNot(one) === undefined)
  if (address === undefined) return undefined
  const { origin, pathname } = new URL(address)
  return `${origin.toLowerCase()}${pathname.replace(/\/+$/u, '')}`
}

/**
 * Why a description gives the guard no address to call, in words, when it gives none. A package
 * that declares a site host may name its server's host {site}, which the build fills per connection.
 */
export function serverRefusal(spec: ApiSpec, siteHost?: string): string | undefined {
  const site = siteHost === undefined ? undefined : `site${siteHost}`
  if (serverOf(spec, site) !== undefined) return undefined
  const varied = addressesOf(spec).some((one) => one.includes('{'))
  return varied
    ? 'its description names its server with a variable, which the guard does not fill live'
    : 'its description names no https server for the guard to call'
}
