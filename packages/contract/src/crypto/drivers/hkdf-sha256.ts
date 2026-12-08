/** HKDF-SHA256 over node:crypto only (FR-6, FR-46): key splitting from a secret, a salt and an info label. */
import { hkdfSync, type KeyObject } from 'node:crypto'

import type { KdfDriver } from './conformance.js'

/** HKDF-SHA256 gives at most 255 blocks of 32 bytes (RFC 5869). */
const MAX = 255 * 32

const fits = (key: KeyObject): boolean => key.type === 'secret' && (key.symmetricKeySize ?? 0) > 0

/** The hkdf-sha256 driver. */
export const hkdfSha256: KdfDriver = {
  kind: 'kdf',
  name: 'hkdf-sha256',
  fits,
  derive({ secret, salt, info, n }) {
    if (!fits(secret)) throw new TypeError('not a secret key')
    if (!Number.isInteger(n) || n < 1 || n > MAX) throw new RangeError('length out of range')
    return new Uint8Array(hkdfSync('sha256', secret, salt, info, n))
  },
}
