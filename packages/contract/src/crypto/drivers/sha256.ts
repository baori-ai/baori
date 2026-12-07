/** SHA-256 over node:crypto only (FR-6, FR-46): the plain digest. */
import { createHash } from 'node:crypto'

import type { DigestDriver } from './conformance.js'

/** The sha256 driver. */
export const sha256: DigestDriver = {
  kind: 'digest',
  name: 'sha256',
  size: 32,
  digest: (message) => new Uint8Array(createHash('sha256').update(message).digest()),
}
