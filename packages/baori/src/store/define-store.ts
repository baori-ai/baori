import type { Connections, StoreChoice } from '@baori/contract'
import { storeFormat } from '@baori/contract'

import { storeBadEntry, storeOutsideFile } from '../errors/config/store.js'

/** What config/store.ts declares: the postgres connection the guard keeps its store in. */
export interface StoreSpec {
  readonly connection: string
}

/** The one file the store is chosen in. */
const storeFile = 'config/store.ts'

const recorded: unknown[] = []

/**
 * Chooses where the guard keeps runs, approvals and memory records, in config/store.ts: the name of
 * a postgres connection of config/connections.ts, and nothing else. With no config/store.ts the
 * guard keeps them in the embedded file storage/baori.db.
 */
export function defineStore<const T extends StoreSpec>(store: T): T {
  recorded.push(store)
  return store
}

/** The store a config file chose, refused outside config/store.ts, none when it chose none. */
export function takeStore(file: string): unknown {
  const calls = recorded.splice(0)
  if (calls.length === 0) return undefined
  if (file !== storeFile) throw storeOutsideFile(file)
  return calls.at(-1)
}

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

/** Compiles the chosen store to .baori/store.json, refusing anything but one postgres connection. */
export function compileStore(declared: unknown, connections: Connections): StoreChoice {
  if (!isRecord(declared)) throw storeBadEntry('is not an object with a connection')
  const other = Object.keys(declared).find((field) => field !== 'connection')
  if (other !== undefined) throw storeBadEntry(`holds ${other}, and it names one connection only`)
  const { connection } = declared
  if (typeof connection !== 'string') throw storeBadEntry('names no connection')
  const found = connections.connections[connection]
  if (found === undefined) {
    throw storeBadEntry(`names ${connection}, which config/connections.ts does not declare`)
  }
  if (found.driver !== 'postgres') {
    throw storeBadEntry(`names ${connection}, whose driver is ${found.driver}, not postgres`)
  }
  if (found.settings.statements !== undefined) {
    throw storeBadEntry(`names ${connection}, which declares statements, so it is no store`)
  }
  return { store: storeFormat, connection }
}
