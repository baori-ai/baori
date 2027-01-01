import type { Connection, Connections } from '@baori/contract'

import { connectorGap, type ConnectorGap } from '../connectors/health.js'
import type { PinState } from '../connectors/mcp/pin-state.js'
import { builtInDrivers, drivers } from './drivers.js'

/** One connection's state for doctor: green when ready, grey naming what is missing and the fix. */
export interface Health {
  readonly name: string
  readonly driver: string
  readonly state: 'green' | 'grey'
  readonly granted: boolean
  readonly missing: readonly string[]
  readonly fix: string | null
  /** What a green row says in place of ready, for a connection whose tools the build compiles. */
  readonly note?: string
  /** The package's test_key_help, verbatim: where a person gets a test key. Plain text, shown as outside text. */
  readonly help?: string
  /** For a model on this machine, its package's words on starting the server, in place of a test key. */
  readonly start?: string
}

/**
 * What health is judged against: the granted names, the env keys that hold a value, and how the
 * pin of each mcp connection stands.
 */
export interface HealthInputs {
  readonly granted: ReadonlySet<string>
  readonly present: ReadonlySet<string>
  readonly pins?: ReadonlyMap<string, PinState>
  /** The connections a webhook route is signed with, whose signing secret must be set. */
  readonly signed?: ReadonlySet<string>
  /** The connections a plan knowledge source names: granted, since the guard reads them with their key. */
  readonly sources?: ReadonlySet<string>
  /** Each package's test_key_help, by driver and by package name, which an MCP connection names. */
  readonly helps?: ReadonlyMap<string, string>
  /** How to start the server of a model on this machine, by driver. */
  readonly starts?: ReadonlyMap<string, string>
}

type Gap = ConnectorGap

const both = (keys: readonly string[]): string =>
  keys.length === 1 ? (keys[0] ?? '') : `${keys.slice(0, -1).join(', ')} and ${String(keys.at(-1))}`

/**
 * The env keys a connection needs set: those it reads with no fallback, and its signing secret when a
 * webhook uses it and its package gives no published public key in its place.
 */
function neededKeys(name: string, connection: Connection, signed?: ReadonlySet<string>): string[] {
  const read = connection.env.filter(({ fallback }) => !fallback).map(({ key }) => key)
  const signing = connection.signing
  const published = signing?.scheme === 'ed25519' && signing.publicKey !== undefined
  const secret = published ? undefined : signing?.secret
  return secret !== undefined && signed?.has(name) === true ? [...read, secret] : read
}

function gapOf(name: string, connection: Connection, inputs: HealthInputs): Gap {
  const { present, pins } = inputs
  const driver = drivers.get(connection.driver)
  if (driver === undefined) {
    return {
      missing: [`driver ${connection.driver} not known`],
      fix:
        `Use one of the drivers ${builtInDrivers()} for ${name} in config/connections.ts, ` +
        'then run baori build.',
    }
  }
  if (driver.hosts && driver.described === undefined && (connection.hosts ?? []).length === 0) {
    return {
      missing: ['no hosts stated'],
      fix: `Add hosts: ['api.example.com'] to ${name} in config/connections.ts, then run baori build.`,
    }
  }
  const keys = neededKeys(name, connection, inputs.signed).filter((key) => !present.has(key))
  const unique = [...new Set(keys)]
  if (unique.length === 0) {
    const described = driver.described !== undefined || driver.connector === true
    return connectorGap(name, connection, { pins, described }) ?? { missing: [], fix: null }
  }
  return {
    missing: unique.map((key) => `${key} not set`),
    fix: `Set ${both(unique)} in .env or the environment, then run baori doctor again.`,
  }
}

/** What its package says of a connection's key, or of the server of a model on this machine. */
function wordsOf(connection: Connection, inputs: HealthInputs): Pick<Health, 'help' | 'start'> {
  const backing = connection.settings.package
  const help = inputs.helps?.get(typeof backing === 'string' ? backing : connection.driver)
  const start = inputs.starts?.get(connection.driver)
  return { ...(help !== undefined && { help }), ...(start !== undefined && { start }) }
}

/** Each connection's state, sorted by name: the one check doctor and dev print from. */
export function connectionHealth(connections: Connections, inputs: HealthInputs): Health[] {
  return Object.entries(connections.connections)
    .sort(([a], [b]) => (a < b ? -1 : Number(a > b)))
    .map(([name, connection]) => {
      const gap = gapOf(name, connection, inputs)
      return {
        name,
        driver: connection.driver,
        state: gap.missing.length === 0 ? 'green' : 'grey',
        granted:
          inputs.granted.has(name) ||
          inputs.signed?.has(name) === true ||
          inputs.sources?.has(name) === true,
        ...gap,
        ...wordsOf(connection, inputs),
      }
    })
}
