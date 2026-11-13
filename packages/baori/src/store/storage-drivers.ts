import type { StoreChoice } from '@baori/contract'

import { dependencyNames, installed } from '../connectors/package/package-reader.js'
import { storeDriverWithoutStore } from '../errors/config/store.js'

/** A memory or knowledge driver as its package's baori block declares it. Nothing in it is run. */
export interface StorageDriver {
  readonly package: string
  readonly driver: string
  readonly kind: 'memory' | 'knowledge'
  readonly wire: number
  readonly durable: boolean
  readonly abilities: { readonly words: boolean; readonly meaning: boolean }
}

const prefixes = ['@baori/memory-', '@baori/knowledge-']

function driverOf(root: string, name: string): StorageDriver[] {
  const block = installed(root, name)?.manifest.baori as Omit<StorageDriver, 'package'> | undefined
  if (block?.kind !== 'memory' && block?.kind !== 'knowledge') return []
  return [{ ...block, package: name }]
}

/** The storage drivers a project depends on, read from each @baori/memory-* and @baori/knowledge-* package.json. */
export function storageDrivers(root: string): StorageDriver[] {
  return dependencyNames(root)
    .filter((name) => prefixes.some((prefix) => name.startsWith(prefix)))
    .flatMap((name) => driverOf(root, name))
}

/**
 * Refuses a Postgres storage driver while config/store.ts names no postgres connection: the driver
 * keeps its rows in the store's own database, so the store must be on Postgres.
 */
export function checkStorageDrivers(
  drivers: readonly StorageDriver[],
  store: StoreChoice | undefined,
): void {
  const postgres = drivers.find((one) => one.driver === 'postgres')
  if (postgres !== undefined && store === undefined) throw storeDriverWithoutStore(postgres.package)
}
