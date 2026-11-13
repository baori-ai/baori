import type { Connection, Connections, ConnectorMetadata } from '@baori/contract'

type SignIn = NonNullable<ConnectorMetadata['signIn']>

import { badSetting } from '../../errors/config/connections.js'
import type { Driver } from '../../connections/drivers.js'

/** What the config child needs to know of a connector package: its driver and the settings its sign-in reads. */
export interface PackageDriverSpec {
  readonly driver: string
  readonly accepts: readonly string[]
}

const settingsBySignIn: Readonly<Record<SignIn['kind'], readonly string[]>> = {
  key: ['key'],
  person: ['clientId', 'clientSecret', 'refreshToken'],
  'client-credentials': ['tenant', 'clientId', 'clientSecret'],
}

/** The setting a connection of a package with a siteHost names its own host in. */
export const siteSetting = 'site'

/** The settings a connection of a package accepts: those its sign-in reads, and site when it serves each customer from a host of their own. */
export function packageSettings(block: ConnectorMetadata): PackageDriverSpec {
  const accepts: string[] = [...settingsBySignIn[block.signIn?.kind ?? 'key']]
  if (block.siteHost !== undefined) accepts.push(siteSetting)
  return { driver: block.driver, accepts }
}

/**
 * A connector package as the connections build knows it: the settings its sign-in reads, each a
 * secret read through env(), a site host in plain words, and no hosts line, since its hosts come
 * from the package and a connection cannot widen them.
 */
export function asPackageDriver(spec: PackageDriverSpec | string): Driver {
  const { driver, accepts } = typeof spec === 'string' ? { driver: spec, accepts: ['key'] } : spec
  return {
    name: driver,
    accepts,
    needs: [],
    hosts: false,
    secret: (setting) => setting !== siteSetting,
    fake: 'optional',
    connector: true,
  }
}

function siteHostOf(name: string, connection: Connection, ending: string): string {
  const site = connection.settings[siteSetting]
  const named = typeof site === 'string' ? site.toLowerCase() : ''
  if (
    named.endsWith(ending) &&
    /^[a-z0-9][a-z0-9.-]*$/u.test(named) &&
    named.length > ending.length
  )
    return named
  throw badSetting(
    'config/connections.ts',
    name,
    `needs site: the one host of its own that ends with ${ending}, in plain words`,
  )
}

/**
 * One package connection as the guard needs it: the hosts its package declares and no other, the
 * site host it names when its package serves each customer from their own host, how the guard
 * signs it in, its fixed headers and its source ability.
 */
export function packageConnection(
  name: string,
  connection: Connection,
  block: ConnectorMetadata,
): Connection {
  const hosts = [...block.hosts]
  if (block.siteHost !== undefined) hosts.push(siteHostOf(name, connection, block.siteHost))
  return {
    ...connection,
    hosts: [...new Set(hosts)].sort(),
    ...(block.signIn !== undefined && { signIn: { ...block.signIn } }),
    ...(block.headers !== undefined && { headers: { ...block.headers } }),
    ...(block.source !== undefined && { source: structuredClone(block.source) }),
  }
}

/** The connections with each connector package connection filled in from its package. */
export function withPackageConnections(
  connections: Connections,
  packages: readonly { readonly block: ConnectorMetadata }[],
): Connections {
  const blocks = new Map(packages.map(({ block }) => [block.driver, block]))
  const filled = Object.entries(connections.connections).map(
    ([name, connection]): [string, Connection] => {
      const block = blocks.get(connection.driver)
      return [name, block === undefined ? connection : packageConnection(name, connection, block)]
    },
  )
  return { ...connections, connections: Object.fromEntries(filled) }
}
