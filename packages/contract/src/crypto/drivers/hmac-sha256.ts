/** HMAC-SHA256 over node:crypto only (FR-6, FR-46): Baori's own message stamp and hidden name tag. */
import { createHmac, type KeyObject } from 'node:crypto'

import type { MacDriver } from './conformance.js'

const fits = (key: KeyObject): boolean => key.type === 'secret' && (key.symmetricKeySize ?? 0) > 0

/** The hmac-sha256 driver. */
export const hmacSha256: MacDriver = {
  kind: 'mac',
  name: 'hmac-sha256',
  fits,
  mac(key, message) {
    if (!fits(key)) throw new TypeError('not a secret key')
    return new Uint8Array(createHmac('sha256', key).update(message).digest())
  },
}
