import type { CatalogCode } from '../../src/index.js'
import { compileStore, defineStore, takeStore } from '../../src/store/define-store.js'

/** The catalog cases of config/store.ts. */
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
]
