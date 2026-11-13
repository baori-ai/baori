import { BuildError } from '../BuildError.js'

/** The catalog entries of config/store.ts. */
export const storeCodes = [
  'store-outside-file',
  'store-bad-entry',
  'store-driver-without-store',
] as const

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

export function storeDriverWithoutStore(pkg: string): BuildError {
  return new BuildError(
    'store-driver-without-store',
    `${pkg} is installed, and config/store.ts names no postgres connection, so it has no database to keep its rows in. Name one with defineStore({ connection: 'orders-db' }) in config/store.ts, or remove ${pkg}, and build again.`,
  )
}
