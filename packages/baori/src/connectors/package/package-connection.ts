import type { Connection, Connections, ConnectorMetadata } from '@baori/contract'

type SignIn = NonNullable<ConnectorMetadata['signIn']>

import type { Driver } from '../../connections/drivers.js'
import { badSetting } from '../../errors/config/connections.js'
import { readSpec } from '../openapi/read-spec.js'
import { accountSettings, requireAccount } from './account/package-account.js'
import { allowSetting, requireListed } from './package-allow.js'
import { mcpPackageConnection } from './package-mcp.js'
import { isMail, mailConnection, mailSettings } from './package-mail.js'
import { databaseConnection, hasStatements } from '../statements/statement-tools.js'
import { serverOf } from '../openapi/servers.js'
import { requireSigV4, sigv4Settings, siteHostOf, siteSetting } from './package-site.js'
import type { ConnectorPackage } from './registry.js'

/** What the config child needs to know of a connector package: its driver and the settings its sign-in reads. */
export interface PackageDriverSpec {
  readonly driver: string
  readonly accepts: readonly string[]
  readonly plain?: readonly string[]
}

const settingsBySignIn: Readonly<Record<SignIn['kind'], readonly string[]>> = {
  key: ['key'],
  person: ['clientId', 'clientSecret'],
  'client-credentials': ['tenant', 'clientId', 'clientSecret'],
}

/** The setting a basic key sign-in sends as the password, after the key as the user name. */
const basicSetting = 'secret'

function signInSettings(signIn: SignIn | undefined): string[] {
  const read = [...settingsBySignIn[signIn?.kind ?? 'key']]
  return signIn?.kind === 'key' && (signIn.basic === true || signIn.sigv4 !== undefined)
    ? [...read, basicSetting]
    : read
}

/** The settings a connection of a package accepts: those its sign-in reads, and site when it serves each customer from a host of their own. */
export function packageSettings(block: ConnectorMetadata): PackageDriverSpec {
  if (isMail(block)) return { driver: block.driver, ...mailSettings }
  const accepts = signInSettings(block.signIn)
  const plain = [
    ...(block.siteHost === undefined ? [] : [siteSetting]),
    ...accountSettings(block),
    ...sigv4Settings(block),
    ...Object.keys(block.options ?? {}),
    ...allowSetting(block),
  ]
  return { driver: block.driver, accepts: [...accepts, ...plain], plain }
}

/**
 * A connector package as the connections build knows it: the settings its sign-in reads, each a
 * secret read through env(), a site host in plain words, and no hosts line, since its hosts come
 * from the package and a connection cannot widen them.
 */
export function asPackageDriver(spec: PackageDriverSpec | string): Driver {
  const {
    driver,
    accepts,
    plain = [],
  } = typeof spec === 'string' ? { driver: spec, accepts: ['key'] } : spec
  return {
    name: driver,
    accepts,
    needs: [],
    hosts: false,
    secret: (setting) => !plain.includes(setting.split('.')[0] ?? ''),
    fake: 'optional',
    connector: true,
  }
}

const ADDRESSES = new Set(['authorize', 'token', 'revoke'])

function signInOf(
  signIn: SignIn | undefined,
  site: string | undefined,
): Pick<Connection, 'signIn' | 'endUser'> {
  if (signIn === undefined) return {}
  const placed = Object.fromEntries(
    Object.entries(signIn)
      .filter(([key]) => signIn.kind !== 'person' || key !== 'endUser')
      .map(([key, value]) => [
        key,
        site !== undefined && ADDRESSES.has(key) ? String(value).replaceAll('{site}', site) : value,
      ]),
  ) as SignIn
  return signIn.kind === 'person' && signIn.endUser === true
    ? { signIn: placed, endUser: true }
    : { signIn: placed }
}

/**
 * One package connection as the guard needs it: the hosts its package declares and no other, the
 * site host it names when its package serves each customer from their own host, how the guard
 * signs it in, its fixed headers, its source ability and the server its description calls.
 */
function packageConnection(
  name: string,
  connection: Connection,
  pack: ConnectorPackage,
): Connection {
  const { block } = pack
  requireListed(block, name, connection.settings)
  requireAccount(block, name, connection.settings)
  const site =
    block.siteHost === undefined ? undefined : siteHostOf(name, connection, block.siteHost)
  requireSigV4(block, name, { settings: connection.settings, site })
  const server = serverOf(readSpec(pack.folder, name, block.description), site)
  const hosts = [...block.hosts, ...(site === undefined ? [] : [site])]
  return {
    ...connection,
    hosts: [...new Set(hosts)].sort(),
    ...signInOf(block.signIn, site),
    ...(block.headers !== undefined && { headers: { ...block.headers } }),
    ...(block.source !== undefined && { source: structuredClone(block.source) }),
    ...(server !== undefined && { server }),
  }
}

function statementConnection(
  name: string,
  connection: Connection,
  pack: ConnectorPackage | undefined,
): Connection {
  if (pack?.block.statements === true) return databaseConnection(name, connection)
  if (connection.driver === 'mysql')
    throw badSetting(
      'config/connections.ts',
      name,
      'is a mysql connection, which needs the package @baori/connector-mysql. Install it',
    )
  throw badSetting(
    'config/connections.ts',
    name,
    'declares statements, which need the package @baori/connector-postgres. Install it, or drop statements to keep this a store connection',
  )
}

/** The connections with each connector package connection filled in from its package. */
export function withPackageConnections(
  connections: Connections,
  packages: readonly ConnectorPackage[],
): Connections {
  const blocks = new Map(packages.map((pack) => [pack.block.driver, pack]))
  const filled = Object.entries(connections.connections).map(
    ([name, connection]): [string, Connection] => {
      const pack = blocks.get(connection.driver)
      if (hasStatements(connection)) return [name, statementConnection(name, connection, pack)]
      if (pack === undefined || pack.block.statements === true) return [name, connection]
      if (isMail(pack.block)) return [name, mailConnection(name, connection, pack.block)]
      if (pack.block.mcp !== undefined) {
        return [
          name,
          mcpPackageConnection(connection, pack, signInOf(pack.block.signIn, undefined)),
        ]
      }
      return [name, packageConnection(name, connection, pack)]
    },
  )
  return { ...connections, connections: Object.fromEntries(filled) }
}
