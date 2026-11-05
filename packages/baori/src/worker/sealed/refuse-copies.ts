import fs from 'node:fs'
import { syncBuiltinESMExports } from 'node:module'

const refusal = (name: string): Error =>
  Object.assign(
    new Error(`fs.${name} is refused in the sealed process, as it can make a symbolic link.`),
    { code: 'ERR_ACCESS_DENIED' },
  )

const refusedCp = (...args: unknown[]): void => {
  const done = args.at(-1)
  if (typeof done !== 'function') throw refusal('cp')
  process.nextTick(done, refusal('cp'))
}

/**
 * Node's permission model denies fs.symlink but lets cp make the same link under the write
 * allowance, and a write through that link passes the check. No other fs call measured makes one.
 * Runs before project code loads, and reaches import of node:fs and node:fs/promises as well.
 */
export function refuseCopies(): void {
  Reflect.set(fs, 'cp', refusedCp)
  Reflect.set(fs, 'cpSync', () => {
    throw refusal('cpSync')
  })
  Reflect.set(fs.promises, 'cp', () => Promise.reject(refusal('promises.cp')))
  syncBuiltinESMExports()
}
