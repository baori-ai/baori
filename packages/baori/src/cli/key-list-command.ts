import { devKey } from '@baori/contract'

import type { Io } from './io.js'
import { readKeys } from './keys/key-file.js'

/** baori key:list: names, permissions and expiry, never a key or a hash. */
export function keyListCommand({ json }: { readonly json: boolean }, io: Io): number {
  const keys = readKeys(io.cwd).map(({ name, permissions, expires }) => ({
    name,
    permissions,
    ...(expires === undefined ? {} : { expires }),
  }))
  const dev = { name: devKey, permissions: ['everything'], mode: 'fakes mode only' }
  if (json) {
    io.out(JSON.stringify({ dev, keys }))
    return 0
  }
  io.out(`${devKey}: everything, fakes mode only, built in`)
  for (const { name, permissions, expires } of keys) {
    io.out(
      `${name}: ${permissions.join(', ')}, ${expires === undefined ? 'never expires' : `expires ${expires}`}`,
    )
  }
  return 0
}
