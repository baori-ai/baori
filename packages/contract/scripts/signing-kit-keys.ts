/**
 * The key part of the signing kit generator: a test key's spec in conformance/signing/cases.json, how a missing key
 * is made, and the PEM text its key entry carries, which may be bent on purpose to prove a refusal.
 */
import * as crypto from 'node:crypto'

import type { SignatureScheme } from '../src/signing/index.js'

/** One test key of the kit: its type, its curve or size, and the scheme its key entry declares. */
export interface KeySpec {
  type: 'ec' | 'rsa' | 'ed25519'
  size: string | number
  scheme: SignatureScheme
  /** Text written after the PEM block, to prove a key entry with anything after its block is refused. */
  pem_after?: string
  /** Writes the PEM block twice, to prove a key entry with a second block is refused. */
  pem_twice?: boolean
}

/** Makes a new private key for a spec. */
export const makeKey = ({ type, size }: KeySpec): crypto.KeyObject =>
  crypto.generateKeyPairSync(type as 'rsa', {
    namedCurve: String(size),
    modulusLength: Number(size),
  }).privateKey

/** The public key entry's PEM text for a private key, written twice or followed by text when its spec asks. */
export const pemFor = (key: crypto.KeyObject, spec?: KeySpec): string => {
  const pem = crypto.createPublicKey(key).export({ format: 'pem', type: 'spki' })
  return `${pem}${spec?.pem_twice === true ? pem : ''}${spec?.pem_after ?? ''}`
}
