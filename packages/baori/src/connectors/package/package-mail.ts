import { isDeepStrictEqual } from 'node:util'

import type { Connection, ConnectorMetadata } from '@baori/contract'

import { badSetting } from '../../errors/config/connections.js'
import { optionInput, type OptionTool } from './package-options.js'

type Endpoint = NonNullable<Connection['mail']>['smtp']

/** The settings a mail connection takes: its two servers and its sender in plain words, its sign-in through env(). */
export const mailSettings: { accepts: string[]; plain: string[] } = {
  accepts: ['username', 'password', 'clientId', 'clientSecret', 'signIn', 'smtp', 'imap', 'from'],
  plain: ['smtp', 'imap', 'from', 'signIn'],
}

/** Whether a package reaches its far side over SMTP and IMAP instead of https. */
export const isMail = (block: ConnectorMetadata): boolean => block.transport === 'mail'

const FILE = 'config/connections.ts'
const MODES = new Set(['implicit', 'starttls'])
const HOST = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+$/u
const ADDRESS = /^[^\s@<>()",;:]{1,64}@[a-z0-9.-]{1,190}\.[a-z]{2,63}$/iu

/** Ports that carry mail in the clear before any upgrade: implicit TLS on one of them is a wrong setting. */
const CLEAR_PORTS = new Set([25, 110, 143, 587])

/** SMTP relay, never a submission port, so a mail connection never sends to it. */
const RELAY_PORT = 25

const EXAMPLES: Readonly<Record<'smtp' | 'imap', string>> = {
  smtp: "{ host: 'smtp.example.com', port: 465, tls: 'implicit' } or port 587 with tls: 'starttls'",
  imap: "{ host: 'imap.example.com', port: 993, tls: 'implicit' } or port 143 with tls: 'starttls'",
}

const isPort = (port: unknown): port is number =>
  typeof port === 'number' && Number.isInteger(port) && port >= 1 && port <= 65535

function problemOf(server: string, given: Record<string, unknown>): string | undefined {
  const { host, port, tls } = given
  if (typeof host !== 'string' || !HOST.test(host)) return `names no plain ${server} host`
  if (!isPort(port)) return `names no ${server} port`
  if (typeof tls !== 'string' || !MODES.has(tls))
    return `gives ${server} the tls setting ${String(tls)}, and only implicit or starttls is accepted`
  if (port === RELAY_PORT || (tls === 'implicit' && CLEAR_PORTS.has(port)))
    return `gives ${server} the plaintext port ${String(port)} with tls ${tls}`
  return undefined
}

function endpointOf(name: string, server: 'smtp' | 'imap', value: unknown): Endpoint {
  const given =
    typeof value === 'object' && value !== null ? (value as Record<string, unknown>) : undefined
  const problem = given === undefined ? `has no ${server} server` : problemOf(server, given)
  if (problem !== undefined)
    throw badSetting(
      FILE,
      name,
      `${problem}. Give ${server} as ${EXAMPLES[server]}; plaintext is never used`,
    )
  return given as unknown as Endpoint
}

/**
 * One mail connection as the guard needs it: its SMTP and IMAP servers with their TLS, its fixed
 * sender, and its hosts the two server hosts and no other. A plaintext port, a tls setting other
 * than implicit or starttls, a missing server or a sender that is not one address stops the build.
 */
export function mailConnection(
  name: string,
  connection: Connection,
  block: ConnectorMetadata,
): Connection {
  const { smtp, imap, from, signIn } = connection.settings
  const sender = typeof from === 'string' ? from : ''
  if (!ADDRESS.test(sender))
    throw badSetting(FILE, name, 'needs from: the one plain address every message is sent from')
  if (signIn !== undefined) return hostedMail(name, connection, block)
  const mail = {
    smtp: endpointOf(name, 'smtp', smtp),
    imap: endpointOf(name, 'imap', imap),
    from: sender,
  }
  portsAllowed(name, connection, [mail.smtp.port, mail.imap.port])
  return {
    ...connection,
    hosts: [...new Set([mail.smtp.host, mail.imap.host])].sort(),
    mail,
  }
}

/**
 * A mail tool's input with its from field fixed to the connection's own sender: the one value the
 * schema accepts and the value it is given, so a proposed message shows it and no caller sets another.
 */
export function senderInput(
  tool: OptionTool,
  settings: Readonly<Record<string, unknown>>,
  given: unknown,
): unknown {
  const { block } = tool
  const input = optionInput(tool, settings, given)
  const from = settings.from
  if (!isMail(block) || typeof from !== 'string' || typeof input !== 'object' || input === null)
    return input
  const { properties } = input as { properties?: Record<string, object> }
  const field = properties?.from
  if (field === undefined) return input
  return { ...input, properties: { ...properties, from: { ...field, const: from, default: from } } }
}

type Hosted = NonNullable<ConnectorMetadata['mailSignIn']>[string]

function portsAllowed(name: string, connection: Connection, ports: readonly number[]): void {
  const declared = connection.live?.ports
  const missing = ports.find((port) => declared !== undefined && !declared.includes(port))
  if (missing === undefined) return
  throw badSetting(
    FILE,
    name,
    `declares live ports that leave out the mail port ${String(missing)}. Add it or drop ports`,
  )
}

function hostedOf(name: string, block: ConnectorMetadata, provider: unknown): [string, Hosted] {
  const offered = block.mailSignIn ?? {}
  const known = Object.keys(offered).sort().join(' or ')
  const hosted = typeof provider === 'string' ? offered[provider] : undefined
  if (typeof provider !== 'string' || hosted === undefined)
    throw badSetting(
      FILE,
      name,
      `names the sign-in ${String(provider)}, and the package offers ${known === '' ? 'none' : known}`,
    )
  return [provider, hosted]
}

function sameServer(
  name: string,
  settings: Readonly<Record<string, unknown>>,
  hosted: Hosted,
): void {
  for (const server of ['smtp', 'imap'] as const) {
    const given = settings[server]
    if (given === undefined || isDeepStrictEqual(given, hosted[server])) continue
    throw badSetting(
      FILE,
      name,
      `signs in on a hosted sign-in, which sends its token only to the provider's own ${server} server ${JSON.stringify(hosted[server])}. Drop ${server} or give that one`,
    )
  }
}

/**
 * A mail connection that signs in on a hosted per-person sign-in: the provider's own SMTP and IMAP
 * servers, its person sign-in kept by the guard for each end user, and the hosts of its sign-in
 * addresses. It takes no username or password, and a server other than the provider's stops the build.
 */
function hostedMail(name: string, connection: Connection, block: ConnectorMetadata): Connection {
  const { settings } = connection
  const from = typeof settings.from === 'string' ? settings.from : ''
  const [provider, hosted] = hostedOf(name, block, settings.signIn)
  const named = [...Object.keys(settings), ...connection.env.map(({ setting }) => setting)]
  if (named.includes('username') || named.includes('password'))
    throw badSetting(
      FILE,
      name,
      `signs in on the ${provider} sign-in, so it takes no username or password. Drop them`,
    )
  sameServer(name, settings, hosted)
  const signIn = Object.fromEntries(
    Object.entries(hosted.signIn).filter(([key]) => key !== 'endUser'),
  ) as unknown as NonNullable<Connection['signIn']>
  portsAllowed(name, connection, [hosted.smtp.port, hosted.imap.port])
  return {
    ...connection,
    hosts: [...new Set([hosted.smtp.host, hosted.imap.host, ...hosted.hosts])].sort(),
    mail: { smtp: { ...hosted.smtp }, imap: { ...hosted.imap }, from, provider },
    signIn,
    endUser: true,
  }
}
