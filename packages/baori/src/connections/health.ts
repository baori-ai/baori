import type { Connection, Connections } from '@baori/contract'

import { builtInDrivers, drivers } from './drivers.js'

/** One connection's state for doctor: green when ready, grey naming what is missing and the fix. */
export interface Health {
  readonly name: string
  readonly driver: string
  readonly state: 'green' | 'grey'
  readonly granted: boolean
  readonly missing: readonly string[]
  readonly fix: string | null
}

/** What health is judged against: the granted names and the env keys that hold a value. */
export interface HealthInputs {
  readonly granted: ReadonlySet<string>
  readonly present: ReadonlySet<string>
}

interface Gap {
  readonly missing: readonly string[]
  readonly fix: string | null
}

const both = (keys: readonly string[]): string =>
  keys.length === 1 ? (keys[0] ?? '') : `${keys.slice(0, -1).join(', ')} and ${String(keys.at(-1))}`

function gapOf(name: string, connection: Connection, present: ReadonlySet<string>): Gap {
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
  const keys = connection.env
    .filter(({ key, fallback }) => !fallback && !present.has(key))
    .map(({ key }) => key)
  const unique = [...new Set(keys)]
  if (unique.length === 0) return { missing: [], fix: null }
  return {
    missing: unique.map((key) => `${key} not set`),
    fix: `Set ${both(unique)} in .env or the environment, then run baori doctor again.`,
  }
}

/** Each connection's state, sorted by name: the one check doctor and dev print from. */
export function connectionHealth(connections: Connections, inputs: HealthInputs): Health[] {
  return Object.entries(connections.connections)
    .sort(([a], [b]) => (a < b ? -1 : Number(a > b)))
    .map(([name, connection]) => {
      const gap = gapOf(name, connection, inputs.present)
      return {
        name,
        driver: connection.driver,
        state: gap.missing.length === 0 ? 'green' : 'grey',
        granted: inputs.granted.has(name),
        ...gap,
      }
    })
}
