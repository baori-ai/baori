import type { CatalogCode } from '../../src/index.js'
import { compileStore, defineStore, takeStore } from '../../src/store/define-store.js'
import { checkStorageDrivers } from '../../src/store/storage-drivers.js'
import { signInCases } from './signin-error-cases.js'

/** The catalog cases of config/store.ts and config/signin.ts. */
export const storeCases: readonly (readonly [CatalogCode, string, () => Promise<unknown>])[] = [
  [
    'store-outside-file',
    'defineStore in a file other than config/store.ts',
    async (): Promise<unknown> => {
      await Promise.resolve()
      defineStore({ connection: 'orders-db' })
      return takeStore('config/connections.ts')
    },
  ],
  [
    'store-bad-entry',
    'a store naming a connection config/connections.ts does not declare',
    async (): Promise<unknown> => {
      await Promise.resolve()
      return compileStore({ connection: 'orders-db' }, { format: 1, connections: {} })
    },
  ],
  [
    'store-driver-without-store',
    'a Postgres memory driver installed while config/store.ts names no postgres connection',
    async (): Promise<unknown> => {
      await Promise.resolve()
      const abilities = { words: true, meaning: false }
      const driver = {
        package: '@baori/memory-postgres',
        driver: 'postgres',
        durable: true,
        abilities,
      }
      checkStorageDrivers([{ ...driver, kind: 'memory', wire: 1 }], undefined)
      return driver
    },
  ],
  ...signInCases,
]
