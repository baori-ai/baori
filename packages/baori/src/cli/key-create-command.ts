import { createHash, randomBytes } from 'node:crypto'

import type { Key } from '@baori/contract'

import { keyTaken } from '../errors/keys.js'
import type { Io } from './io.js'
import { readKeys, writeKeys } from './keys/key-file.js'
import type { CreateFlags } from './keys/key-flags.js'

const dayMs = 86_400_000

/**
 * baori key:create: 32 random bytes, printed once; only the SHA-256 is kept. Nothing reachable over HTTP can do this,
 * as it writes the local file only.
 */
export function keyCreateCommand({ name, permissions, days }: CreateFlags, io: Io): number {
  const keys = readKeys(io.cwd)
  if (keys.some((key) => key.name === name)) throw keyTaken(name)
  const value = `bk_${randomBytes(32).toString('base64url')}`
  const hash = createHash('sha256').update(value).digest('hex')
  const expires =
    days === undefined ? {} : { expires: new Date(Date.now() + days * dayMs).toISOString() }
  writeKeys(io.cwd, [
    ...keys,
    { name, hash, permissions: [...permissions] as Key['permissions'], ...expires },
  ])
  io.out(
    `Made the key ${name}, which may ${permissions.join(', ')}${days === undefined ? '' : ` for ${String(days)} days`}.`,
  )
  io.out('This is the only time it is shown. Keep it now; Baori keeps only a hash of it:')
  io.out(value)
  return 0
}
