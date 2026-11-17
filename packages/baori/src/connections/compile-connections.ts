import type { Connection, Connections, EnvKey, Plain } from '@baori/contract'

import { connectionsFormat } from '@baori/contract'

import { badSetting, toolsList } from '../errors/config/connections.js'
import { livePolicy } from '../compile/config/live-policy.js'
import type { ConnectionSpec } from './define-connections.js'
import { driverOf } from './drivers.js'
import { isEnvRead } from './env.js'
import { connectionHosts, type Owner } from './hosts.js'
import { plainSettings } from './secrets.js'
import { webhookDriver, webhookSigning } from '../webhooks/signing.js'

/** One connection as a config file declared it. */
export interface Declared extends Owner {
  readonly spec: ConnectionSpec
}

interface Split {
  readonly plain: Plain | undefined
  readonly env: EnvKey[]
}

const byName = <T>(entries: [string, T][]): [string, T][] =>
  entries.sort(([a], [b]) => (a < b ? -1 : Number(a > b)))

function split(value: unknown, setting: string): Split {
  if (isEnvRead(value))
    return { plain: undefined, env: [{ setting, key: value.key, fallback: value.fallback }] }
  if (Array.isArray(value)) {
    const parts = value.map((item: unknown, at) => split(item, `${setting}.${String(at)}`))
    return {
      plain: parts.flatMap((part) => (part.plain === undefined ? [] : [part.plain])),
      env: parts.flatMap((part) => part.env),
    }
  }
  if (typeof value === 'object' && value !== null)
    return splitMap(value as Record<string, unknown>, `${setting}.`)
  return { plain: value as Plain, env: [] }
}

function splitMap(map: Record<string, unknown>, prefix: string): Split {
  const plain: Record<string, Plain> = {}
  const env: EnvKey[] = []
  for (const [name, value] of byName(Object.entries(map))) {
    const part = split(value, `${prefix}${name}`)
    if (part.plain !== undefined) plain[name] = part.plain
    env.push(...part.env)
  }
  return { plain, env }
}

function checkSettings(declared: Declared, accepts: readonly string[]): void {
  const { file, connection, spec } = declared
  if ('tools' in spec)
    throw toolsList(
      file,
      connection,
      Array.isArray(spec.tools) ? spec.tools.join(', ') : 'using it',
    )
  const unknown = Object.keys(spec).find((name) => name !== 'driver' && !accepts.includes(name))
  if (unknown === undefined) return
  if (unknown === 'refreshToken')
    throw badSetting(
      file,
      connection,
      `has the setting refreshToken, but the guard keeps a person's sign-in itself, so drop it and run baori connect ${connection}`,
    )
  const taken = accepts.length === 0 ? 'takes no settings' : `takes ${accepts.join(', ')}`
  throw badSetting(
    file,
    connection,
    `has the setting ${unknown}, but the driver ${spec.driver} ${taken}`,
  )
}

/** The drivers whose connections may declare statements a connector package runs. */
const DATABASES = new Set(['postgres', 'mysql'])

function compileOne(declared: Declared): Connection {
  const spec = Object.fromEntries(Object.entries(declared.spec).filter(([key]) => key !== 'live'))
  const compiled = compileSettings({ ...declared, spec: spec as ConnectionSpec })
  const callable =
    compiled.driver === 'openapi' ||
    (DATABASES.has(compiled.driver) && 'statements' in declared.spec) ||
    driverOf(declared.file, declared.connection, compiled.driver).connector === true
  const live = livePolicy(declared, declared.spec.live, callable)
  return live === undefined ? compiled : { ...compiled, live }
}

function compileSettings(declared: Declared): Connection {
  const { driver: name, hosts, ...settings } = declared.spec
  const driver = driverOf(declared.file, declared.connection, name)
  checkSettings(declared, driver.accepts)
  const secret = plainSettings(settings, '').find(driver.secret)
  if (secret !== undefined)
    throw badSetting(
      declared.file,
      declared.connection,
      `gives the secret setting ${secret} as a plain value. Read it with env('<KEY>') so the ` +
        'value stays out of every compiled file',
    )
  const { plain, env } = splitMap(settings, '')
  const compiled = { driver: driver.name, settings: plain as Record<string, Plain>, env }
  if (driver.name === webhookDriver.name)
    return { ...compiled, signing: webhookSigning(declared, compiled) }
  if (!driver.hosts) return compiled
  if (isEnvRead(hosts))
    throw badSetting(
      declared.file,
      declared.connection,
      'reads hosts through env(); state them plainly',
    )
  return { ...compiled, hosts: connectionHosts(declared, driver, { hosts, settings }) }
}

/** Compiles connections to the file the guard and doctor read: names, drivers, plain settings, key names and hosts. */
export function compileConnections(declared: readonly Declared[]): Connections {
  const entries = declared.map((one): [string, Connection] => [one.connection, compileOne(one)])
  return { format: connectionsFormat, connections: Object.fromEntries(byName(entries)) }
}
