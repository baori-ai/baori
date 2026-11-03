#!/usr/bin/env node
export class Store {
  /** Reads one key. */
  read(key: string): unknown {
    // @ts-expect-error the store is filled at runtime by the loader
    const value: string = globalThis.store[key]
    // eslint-disable-next-line no-console -- the CLI prints this line
    console.log(value)
    return /\/\/ not a comment/.test(value)
  }
}
