import type { Connections, ConnectorMetadata, UsageChoice } from '@baori/contract'
import { usageFormat } from '@baori/contract'

import type { ConnectorPackage } from '../connectors/package/registry.js'
import { memoryHome, noDocumentHome, unknownConnection } from './errors.js'

/** Where one knowledge set lives: the run database, or a connection by name, in a folder of it. */
export interface KnowledgeHome {
  readonly home: 'run-database' | (string & {})
  readonly folder?: string
}

/** Where memory lives: the run database only. */
export interface MemoryHome {
  readonly home: 'run-database'
}

/** What config/knowledge.ts and config/memory.ts declared, as the config child picked it. */
export interface UsageDeclared {
  readonly knowledge?: unknown
  readonly memory?: unknown
}

const knowledgeCalls: unknown[] = []
const memoryCalls: unknown[] = []

/** Names the home of each knowledge set, in config/knowledge.ts. A set left out lives in the run database. */
export function defineKnowledgeHomes<const T extends Record<string, KnowledgeHome>>(homes: T): T {
  knowledgeCalls.push(homes)
  return homes
}

/** Names where memory lives, in config/memory.ts: the run database. */
export function defineMemoryHomes<const T extends MemoryHome>(home: T): T {
  memoryCalls.push(home)
  return home
}

/** The homes a config file declared, the last of each kind kept, none when it declared none. */
// eslint-disable-next-line @typescript-eslint/no-unused-vars -- the frozen seam signature; W2 fills the check
export function takeUsage(_file: string): UsageDeclared | undefined {
  const knowledge = knowledgeCalls.splice(0).at(-1)
  const memory = memoryCalls.splice(0).at(-1)
  if (knowledge === undefined && memory === undefined) return undefined
  return {
    ...(knowledge !== undefined && { knowledge }),
    ...(memory !== undefined && { memory }),
  }
}

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const RUN_DATABASE = 'run-database'

/** Why a package cannot be a home, or nothing when its documentHome names tools that store, list and update. */
export function homeProblem(block: ConnectorMetadata): string | undefined {
  const home = block.documentHome
  if (home === undefined) return 'declares no documentHome'
  const update = block.tools[home.update.tool]
  if (block.tools[home.store]?.access !== 'write') {
    return `its store tool ${home.store} is not a write tool`
  }
  if (block.tools[home.list]?.access !== 'read') {
    return `its list tool ${home.list} is not a read tool`
  }
  if (update?.access !== 'write') return `its update tool ${home.update.tool} is not a write tool`
  if (update.fields[home.update.ifMatch] === undefined) {
    return `its update tool ${home.update.tool} has no ${home.update.ifMatch} field to take the precondition`
  }
  return undefined
}

interface Known {
  readonly connections: Connections
  readonly packages: readonly ConnectorPackage[]
}

function homeOf(set: string, declared: unknown, known: Known): UsageChoice['knowledge'][string] {
  const { connections, packages } = known
  const names = Object.keys(connections.connections)
  const home = isRecord(declared) ? declared.home : undefined
  if (typeof home !== 'string') throw unknownConnection(set, String(home), names)
  const folder =
    isRecord(declared) && typeof declared.folder === 'string' ? { folder: declared.folder } : {}
  if (home === RUN_DATABASE) return { home, ...folder }
  const connection = connections.connections[home]
  if (connection === undefined) throw unknownConnection(set, home, names)
  const block = packages.find((one) => one.block.driver === connection.driver)?.block
  const why =
    block === undefined
      ? 'is not a connector package, so it declares no documentHome'
      : homeProblem(block)
  if (why !== undefined) throw noDocumentHome({ set, name: home, driver: connection.driver, why })
  return { home, ...folder }
}

/**
 * Compiles the declared homes to .baori/usage.json. A set not named lives in the run database; a set
 * named on a connection needs that connection to exist and its connector package to declare a
 * documentHome whose tools store, list and update. Memory stays in the run database, so any other
 * home fails the build.
 */
export function compileUsage(
  declared: UsageDeclared | undefined,
  connections: Connections,
  packages: readonly ConnectorPackage[] = [],
): UsageChoice {
  const memory = declared?.memory
  const memoryNamed = isRecord(memory) ? memory.home : undefined
  if (memory !== undefined && memoryNamed !== RUN_DATABASE) throw memoryHome(String(memoryNamed))
  const sets = isRecord(declared?.knowledge) ? declared.knowledge : {}
  return {
    format: usageFormat,
    memory: { home: RUN_DATABASE },
    knowledge: Object.fromEntries(
      Object.entries(sets)
        .sort(([a], [b]) => a.localeCompare(b))
        .map(([set, one]) => [set, homeOf(set, one, { connections, packages })]),
    ),
  }
}
