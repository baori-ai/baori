import { keyUnknown } from '../errors/keys.js'
import type { Io } from './io.js'
import { readKeys, writeKeys } from './keys/key-file.js'

/** baori key:revoke: removes the key; a running guard refuses it on its next request. */
export function keyRevokeCommand(name: string, io: Io): number {
  const keys = readKeys(io.cwd)
  if (!keys.some((key) => key.name === name)) throw keyUnknown(name)
  writeKeys(
    io.cwd,
    keys.filter((key) => key.name !== name),
  )
  io.out(`Revoked the key ${name}. A running guard refuses it from its next request.`)
  return 0
}
