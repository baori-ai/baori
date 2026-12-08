/**
 * ML-DSA-65 over node:crypto only (FR-6, FR-46): pure ML-DSA with an empty context string. A public key travels as its
 * raw 1952-byte FIPS 204 encoding and is imported as JWK {kty: 'AKP', alg: 'ML-DSA-65'} (FR-43, FR-48).
 */
import {
  createPublicKey,
  generateKeyPairSync,
  sign,
  verify,
  type webcrypto,
  type KeyObject,
} from 'node:crypto'

import type { SignDriver } from './conformance.js'

/** The length of an ML-DSA-65 public key (FIPS 204). */
const PUBLIC_SIZE = 1952

const fits = (key: KeyObject): boolean => key.asymmetricKeyType === 'ml-dsa-65'

const publicOf = (key: KeyObject): KeyObject =>
  key.type === 'private' ? createPublicKey(key) : key

/** The ml-dsa-65 driver. */
export const mlDsa65: SignDriver = {
  kind: 'sign',
  name: 'ml-dsa-65',
  fits,
  newKey: () => generateKeyPairSync('ml-dsa-65'),
  sign(key, message) {
    if (key.type !== 'private' || !fits(key)) throw new TypeError('not an ML-DSA-65 private key')
    return sign(null, message, key)
  },
  verify(key, message, signature) {
    return fits(key) && verify(null, message, publicOf(key), signature)
  },
  encode(key) {
    const { pub } = publicOf(key).export({ format: 'jwk' }) as { pub?: unknown }
    if (!fits(key) || typeof pub !== 'string') throw new TypeError('not an ML-DSA-65 key')
    return new Uint8Array(Buffer.from(pub, 'base64url'))
  },
  decode(raw) {
    if (raw.length !== PUBLIC_SIZE) throw new TypeError('not an ML-DSA-65 public key')
    const pub = Buffer.from(raw).toString('base64url')
    const jwk = { kty: 'AKP', alg: 'ML-DSA-65', pub } as webcrypto.JsonWebKey
    return createPublicKey({ key: jwk, format: 'jwk' })
  },
}
