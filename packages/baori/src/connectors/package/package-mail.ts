import type { Connection, ConnectorMetadata } from '@baori/contract'

import { badSetting } from '../../errors/config/connections.js'
import { optionInput, type OptionTool } from './package-options.js'

type Endpoint = NonNullable<Connection['mail']>['smtp']

/** The settings a mail connection takes: its two servers and its sender in plain words, its sign-in through env(). */
export const mailSettings = {
  accepts: ['username', 'password', 'smtp', 'imap', 'from'],
  plain: ['smtp', 'imap', 'from'],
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

const example = (server: string): string =>
  server === 'smtp'
    ? "{ host: 'smtp.example.com', port: 465, tls: 'implicit' } or port 587 with tls: 'starttls'"
    : "{ host: 'imap.example.com', port: 993, tls: 'implicit' } or port 143 with tls: 'starttls'"

const isPort = (port: unknown): port is number =>
  typeof port === 'number' && Number.isInteger(port) && port >= 1 && port <= 65535

const isClear = (port: number, tls: string): boolean =>
  port === RELAY_PORT || (tls === 'implicit' && CLEAR_PORTS.has(port))

function problemOf(server: string, given: Record<string, unknown>): string | undefined {
  const { host, port, tls } = given
  if (typeof host !== 'string' || !HOST.test(host)) return `names no plain ${server} host`
  if (!isPort(port)) return `names no ${server} port`
  if (typeof tls !== 'string' || !MODES.has(tls))
    return `gives ${server} the tls setting ${String(tls)}, and only implicit or starttls is accepted`
  if (isClear(port, tls))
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
      `${problem}. Give ${server} as ${example(server)}; plaintext is never used`,
    )
  return given as unknown as Endpoint
}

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

/**
 * One mail connection as the guard needs it: its SMTP and IMAP servers with their TLS, its fixed
 * sender, and its hosts the two server hosts and no other. A plaintext port, a tls setting other
 * than implicit or starttls, a missing server or a sender that is not one address stops the build.
 */
export function mailConnection(name: string, connection: Connection): Connection {
  const { smtp, imap, from } = connection.settings
  const sender = typeof from === 'string' ? from : ''
  if (!ADDRESS.test(sender))
    throw badSetting(FILE, name, 'needs from: the one plain address every message is sent from')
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
