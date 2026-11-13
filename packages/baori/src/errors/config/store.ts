import { BuildError } from '../BuildError.js'

/** The catalog entries of config/store.ts. */
export const storeCodes = ['store-outside-file', 'store-bad-entry'] as const

export function storeOutsideFile(file: string): BuildError {
  return new BuildError(
    'store-outside-file',
    `${file} calls defineStore. Choose the store in config/store.ts only.`,
  )
}

export function storeBadEntry(why: string): BuildError {
  return new BuildError(
    'store-bad-entry',
    `config/store.ts ${why}. Name one postgres connection of config/connections.ts, such as defineStore({ connection: 'orders-db' }), and build again.`,
  )
}
