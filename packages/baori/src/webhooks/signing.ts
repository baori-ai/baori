import type { Connection, ConnectionSigning, Connections, Entries } from '@baori/contract'

import type { KeyOwners } from '../compile/config/child-main.js'
import type { Driver } from '../connections/drivers.js'
import { allowListed } from '../connectors/package/package-allow.js'
import { mcpPackagesOf } from '../connectors/package/package-mcp.js'
import type { ConnectorPackage } from '../connectors/package/registry.js'
import { badSetting } from '../errors/config/connections.js'

/** The setting the webhook driver reads its signing secret through, with env() only. */
const SECRET = 'secret'

/**
 * The built-in webhook driver: a generic hmac-sha256 signature over the timestamp and the raw body.
 * Its defaults are Zendesk's; each header and the encoding may be named instead.
 */
export const webhookDriver: Driver = {
  name: 'webhook',
  accepts: [SECRET, 'signatureHeader', 'timestampHeader', 'deliveryHeader', 'encoding'],
  needs: [SECRET],
  hosts: false,
  secret: (setting) => setting === SECRET,
  fake: 'optional',
}

const defaults = {
  signatureHeader: 'X-Zendesk-Webhook-Signature',
  timestampHeader: 'X-Zendesk-Webhook-Signature-Timestamp',
  deliveryHeader: 'X-Zendesk-Webhook-Invocation-Id',
  encoding: 'base64',
} as const

const text = (settings: Connection['settings'], name: keyof typeof defaults): string => {
  const value = settings[name]
  return typeof value === 'string' ? value : defaults[name]
}

/** Where a declared connection is, for the sentences. */
interface Where {
  readonly file: string
  readonly connection: string
}

/** The signing of a compiled webhook driver connection: the key name of its secret and its headers. */
export function webhookSigning(where: Where, compiled: Connection): ConnectionSigning {
  const secret = compiled.env.find(({ setting }) => setting === SECRET)
  if (secret === undefined) {
    throw badSetting(
      where.file,
      where.connection,
      "has no secret. Read it with secret: env('<KEY>')",
    )
  }
  const encoding = text(compiled.settings, 'encoding')
  if (encoding !== 'hex' && encoding !== 'base64') {
    throw badSetting(
      where.file,
      where.connection,
      `has the encoding ${encoding}; use hex or base64`,
    )
  }
  return {
    scheme: 'hmac-sha256',
    secret: secret.key,
    deliveryId: { header: text(compiled.settings, 'deliveryHeader') },
    signatureHeader: text(compiled.settings, 'signatureHeader'),
    timestampHeader: text(compiled.settings, 'timestampHeader'),
    encoding,
  }
}

function packageSigning(
  pack: ConnectorPackage,
  connection: Connection,
): ConnectionSigning | undefined {
  const declared = pack.block.webhook
  if (declared === undefined) return undefined
  const { signing: scheme, secret, deliveryId, account: field, events, ...rest } = declared
  const options = Object.fromEntries(
    Object.entries(rest).filter(([key]) => key !== 'registration'),
  ) as Omit<typeof rest, 'registration'>
  const id = connection.settings.account
  const account = field !== undefined && typeof id === 'string' ? { account: { field, id } } : {}
  const listed = allowListed(pack.block, connection.settings)
  return {
    scheme,
    ...(secret === undefined ? {} : { secret }),
    deliveryId: deliveryId ?? { header: 'X-Request-Id' },
    ...options,
    ...account,
    ...listed,
    ...(events === undefined ? {} : { events }),
  }
}

/**
 * The connections with the signing of each connector package connection whose package declares a
 * webhook block, and its secret's key named among the keys .env.example lists. A hint webhook names
 * no secret, as its notices are never signed. Names only.
 */
export function withPackageSigning(
  connections: Connections,
  keys: readonly KeyOwners[],
  packages: readonly ConnectorPackage[],
): { connections: Connections; keys: KeyOwners[] } {
  const packs = new Map(packages.map((pack) => [pack.block.driver, pack]))
  const backed = mcpPackagesOf(connections, packages)
  const owners = new Map(keys.map(({ key, owners: names }) => [key, [...names]]))
  const filled = Object.entries(connections.connections).map(
    ([name, connection]): [string, Connection] => {
      const pack = backed.get(name) ?? packs.get(connection.driver)
      const signing = pack === undefined ? undefined : packageSigning(pack, connection)
      if (signing === undefined) return [name, connection]
      const { secret } = signing
      if (secret !== undefined)
        owners.set(secret, [...new Set([...(owners.get(secret) ?? []), name])].sort())
      return [name, { ...connection, signing }]
    },
  )
  const listed = [...owners.entries()].sort(([a], [b]) => (a < b ? -1 : Number(a > b)))
  return {
    connections: { ...connections, connections: Object.fromEntries(filled) },
    keys: listed.map(([key, names]) => ({ key, owners: names })),
  }
}

/** The connections a compiled webhook route is signed with, so doctor holds their secret required. */
export function signedConnections(entries: Entries | undefined): Set<string> {
  return new Set(
    (entries?.routes ?? []).flatMap((route) =>
      route.auth.kind === 'signature' && route.auth.connection !== undefined
        ? [route.auth.connection]
        : [],
    ),
  )
}
