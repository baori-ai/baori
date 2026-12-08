/**
 * ECDSA P-256 with SHA-256 over node:crypto only (FR-6, FR-46). Signatures are ASN.1 DER, as Baori signs today. A
 * public key travels as SPKI DER (FR-48).
 */
import { createPublicKey, generateKeyPairSync, sign, verify, type KeyObject } from 'node:crypto'

import type { SignDriver } from './conformance.js'

const fits = (key: KeyObject): boolean =>
  key.asymmetricKeyType === 'ec' && key.asymmetricKeyDetails?.namedCurve === 'prime256v1'

const publicOf = (key: KeyObject): KeyObject =>
  key.type === 'private' ? createPublicKey(key) : key

/** The ecdsa-p256-sha256 driver. */
export const ecdsaP256: SignDriver = {
  kind: 'sign',
  name: 'ecdsa-p256-sha256',
  fits,
  newKey: () => generateKeyPairSync('ec', { namedCurve: 'P-256' }),
  sign(key, message) {
    if (key.type !== 'private' || !fits(key)) throw new TypeError('not an ECDSA P-256 private key')
    return sign('sha256', message, key)
  },
  verify(key, message, signature) {
    return fits(key) && verify('sha256', message, publicOf(key), signature)
  },
  encode: (key) => new Uint8Array(publicOf(key).export({ format: 'der', type: 'spki' })),
  decode(raw) {
    const key = createPublicKey({ key: Buffer.from(raw), format: 'der', type: 'spki' })
    if (!fits(key)) throw new TypeError('not an ECDSA P-256 public key')
    return key
  },
}
