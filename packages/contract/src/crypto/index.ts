/**
 * @baori/contract/crypto (FR-50): the only door Node code uses for cryptography. Code asks for a job; the algorithm
 * comes from the shipped crypto-suite.json. It never exports a driver, the registry or a way to replace the suite.
 *
 * The request, sealing, stamp, key-splitting and digest jobs resolve through the driver registry (jobs.ts); the
 * long-lived jobs follow the two-lock rule (twolock.ts). The stricter setting (stricter.ts) is still a seam that
 * refuses with a CryptoRefusal.
 */
import { createHash } from 'node:crypto'

import { jobsFor } from './jobs.js'
import { CryptoRefusal, loadCryptoSuite } from './suite.js'
import { shippedTwoLock } from './twolock.js'
import type {
  CryptoSetting,
  CryptoSuite,
  Job,
  KeyRecord,
  Opened,
  SecretKeyRef,
  Signature,
  SigningKey,
  StricterResult,
} from './types.js'

export { CryptoRefusal, compareVersions, loadCryptoSuite } from './suite.js'
export type {
  CryptoReport,
  CryptoSetting,
  CryptoSuite,
  Job,
  KeyRecord,
  Opened,
  SecretKeyRef,
  Signature,
  SigningKey,
  StricterResult,
} from './types.js'

/** The shipped suite, read and checked once when the module loads. */
export const cryptoSuite: Readonly<CryptoSuite> = loadCryptoSuite()

const notBuiltText = (job: Job): string =>
  `The ${job} job is not built in this package yet; join its driver first.`

const notBuilt = (job: Job): never => {
  throw new CryptoRefusal(job, notBuiltText(job))
}

/** Signs a long-lived payload with every key of one generation: one signature per suite algorithm (two locks). */
export const signLongLived: (
  generation: SigningKey[],
  payload: Uint8Array,
) => Promise<Signature[]> = (generation, payload) =>
  shippedTwoLock().signLongLived(generation, payload)

/* eslint-disable max-params -- verifyLongLived and deriveKey keep the frozen FR-50 signatures. */

/** Verifies a long-lived payload by generation; throws a CryptoRefusal unless one generation carries every lock. */
export const verifyLongLived: (
  keys: KeyRecord[],
  payload: Uint8Array,
  sigs: Signature[],
  now?: Date,
) => { generation: string } = (keys, payload, sigs, now) =>
  shippedTwoLock().verify({ keys, payload, sigs, now: now ?? new Date() })

const shipped = jobsFor(cryptoSuite)

/** Signs a request with the one request lock. */
export const signRequest: (key: SigningKey, payload: Uint8Array) => Promise<Signature> =
  shipped.signRequest

/** Verifies a request signature; throws a CryptoRefusal when it does not verify. */
export const verifyRequest: (key: KeyRecord, payload: Uint8Array, sig: Signature) => void =
  shipped.verifyRequest

/** Seals a value under a key, bound to the caller's context (crypto/sealed-format.md). */
export const seal: (key: SecretKeyRef, plaintext: Uint8Array, context: Uint8Array) => Uint8Array =
  shipped.seal

/** Opens a sealed value with the key it names; throws a CryptoRefusal when it cannot. */
export const open: (
  keys: (kid: string) => SecretKeyRef | undefined,
  sealed: Uint8Array,
  context: Uint8Array,
) => Opened = shipped.open

/** Baori's own message stamp. */
export const mac: (key: SecretKeyRef, message: Uint8Array) => Uint8Array = shipped.mac

/** A hidden name tag: a keyed digest. */
export const keyedDigest: (key: SecretKeyRef, message: Uint8Array) => Uint8Array =
  shipped.keyedDigest

/** Key splitting: n bytes derived from a secret, a salt and an info label. */
export const deriveKey: (
  secret: SecretKeyRef,
  salt: Uint8Array,
  info: string,
  n: number,
) => Uint8Array = shipped.deriveKey

/* eslint-enable max-params */

/** A plain digest. */
export const digest: (message: Uint8Array) => Uint8Array = shipped.digest

/** The key id of a public key: "k1:" and the hex of the first 16 bytes of SHA-256(alg, 0x00, public key) (FR-43). */
export function keyId(alg: string, publicKey: Uint8Array): string {
  const sum = createHash('sha256')
    .update(alg)
    .update(new Uint8Array([0]))
    .update(publicKey)
    .digest()
  return `k1:${sum.subarray(0, 16).toString('hex')}`
}

export { decodePublicKey, encodePublicKey } from './registry.js'

/** Checks a customer crypto setting: it may only be stricter than the suite (D179). */
export const checkStricter: (setting: CryptoSetting, suite?: CryptoSuite) => StricterResult = () =>
  notBuilt('signing.request')
