import type { Connection, Connections, ConnectorTool } from '@baori/contract'

import { badSetting } from '../../errors/config/connections.js'
import type { ToolEntries } from '../compile-tools.js'
import { digestOf } from '../tool-hash.js'
import { grantName } from '../tool-name.js'

const FILE = 'config/connections.ts'
const ENTRY = /^[a-z][a-z0-9-]*$/u
const ENVIRONMENT = /^[a-z0-9][a-z0-9-]*$/u

/** The driver of a connection to an agent in another runtime, whose entries the guard calls signed (E5). */
const AGENT_DRIVER = 'agent'

/** The one route a callee serves calls between agents on. */
const PEERS_PREFIX = '/peers/'

const OBJECT = { type: 'object' } as const

function environmentOf(name: string, connection: Connection): string {
  const { environment } = connection.settings
  if (typeof environment !== 'string' || !ENVIRONMENT.test(environment))
    throw badSetting(
      FILE,
      name,
      "needs environment: the callee runtime's environment id, such as 'desk-production'",
    )
  return environment
}

function entriesOf(name: string, connection: Connection): string[] {
  const { entries } = connection.settings
  if (!Array.isArray(entries) || entries.length === 0)
    throw badSetting(
      FILE,
      name,
      "needs entries: the http entries of the callee it calls, such as ['refund']",
    )
  const stray = entries.find((entry) => typeof entry !== 'string' || !ENTRY.test(entry))
  if (stray !== undefined)
    throw badSetting(
      FILE,
      name,
      `names the entry ${typeof stray === 'string' ? stray : JSON.stringify(stray)}, but an entry is lower case letters, digits and hyphens`,
    )
  return [...new Set(entries as string[])].sort()
}

function toolOf(name: string, environment: string, entry: string): ConnectorTool {
  const description = `Calls the ${entry} entry of the agent in ${environment}, signed both ways.`
  const path = `${PEERS_PREFIX}${entry}`
  const hash = digestOf({ name: entry, description, input: OBJECT, output: OBJECT, path })
  return {
    connection: name,
    source: 'openapi',
    access: 'write',
    description,
    input: { ...OBJECT },
    output: { ...OBJECT },
    hash,
    method: 'POST',
    path,
  }
}

/**
 * The tools of every agent connection: one write tool <connection>/<entry> per entry it names. The
 * guard sends each call itself, signed with its runtime's key and checked against the signed
 * who-may-call-whom list, so the worker never signs and holds no key.
 */
export function agentTools(connections: Connections): ToolEntries {
  return Object.keys(connections.connections)
    .sort()
    .flatMap((name): ToolEntries => {
      const connection = connections.connections[name]
      if (connection?.driver !== AGENT_DRIVER) return []
      const environment = environmentOf(name, connection)
      return entriesOf(name, connection).map((entry) => [
        grantName(name, entry),
        toolOf(name, environment, entry),
      ])
    })
}
