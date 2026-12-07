/**
 * The Node driver registry and the jobs it serves (FR-46, FR-50). Drivers wrap node:crypto only; a job finds its
 * driver by the algorithm the suite names, never by a caller's choice. index.ts re-exports the jobs of the shipped
 * suite; it never exports this registry, register or jobsFor, which exist for the two-lock rule, tests and the drill.
 */
import { createHash, type KeyObject } from 'node:crypto'

import { aes256Gcm } from './drivers/aes-256-gcm.js'
import { ecdsaP256 } from './drivers/ecdsa-p256.js'
import { hkdfSha256 } from './drivers/hkdf-sha256.js'
import { hmacSha256 } from './drivers/hmac-sha256.js'
import { mlDsa65 } from './drivers/ml-dsa-65.js'
import type { Driver, SealDriver, SignDriver } from './drivers/conformance.js'
import { sha256 } from './drivers/sha256.js'
import { CryptoRefusal } from './suite.js'
import type { Job, KeyRecord, Opened, SecretKeyRef, Signature, SigningKey } from './types.js'

const drivers = new Map<string, Driver>()

/** Adds a driver; a second driver with a known name or cipher id is refused. */
export function register(driver: Driver): void {
  const clash = [...drivers.values()].some(
    (known) =>
      known.name === driver.name ||
      (known.kind === 'seal' && driver.kind === 'seal' && known.cipherId === driver.cipherId),
  )
  if (clash) throw new Error(`A crypto driver named ${driver.name} is already registered.`)
  drivers.set(driver.name, driver)
}

/** The driver with a name. */
export const lookup = (name: string): Driver | undefined => drivers.get(name)

/** Whether a driver exists for a name, for suiteProblems. */
export const registered = (name: string): boolean => drivers.has(name)

/** The sealing driver with a cipher id. */
export const sealDriverById = (id: number): SealDriver | undefined =>
  [...drivers.values()].find((d): d is SealDriver => d.kind === 'seal' && d.cipherId === id)

for (const driver of [ecdsaP256, mlDsa65, aes256Gcm, hmacSha256, hkdfSha256, sha256]) {
  register(driver)
}

/** The driver of a kind for an algorithm, or a refusal naming the job. */
export function driverOf<K extends Driver['kind']>(
  job: Job,
  name: string | undefined,
  kind: K,
): Extract<Driver, { kind: K }> {
  const driver = name === undefined ? undefined : drivers.get(name)
  if (driver?.kind !== kind) {
    throw new CryptoRefusal(job, `The ${job} job has no ${name ?? 'named'} driver in this build.`)
  }
  return driver as Extract<Driver, { kind: K }>
}

/** The key id of a public key (FR-43): "k1:" and the hex of the first 16 bytes of SHA-256(alg, 0x00, key). */
export function keyIdOf(alg: string, publicKey: Uint8Array): string {
  const sum = createHash('sha256')
    .update(alg)
    .update(new Uint8Array([0]))
    .update(publicKey)
  return `k1:${sum.digest().subarray(0, 16).toString('hex')}`
}

export const signDriver = (alg: string): SignDriver => driverOf('signing.longLived', alg, 'sign')

/** A public key as it travels in a key record: base64url SPKI DER for ECDSA, the raw bytes for ML-DSA-65. */
export function encodePublicKey(alg: string, key: KeyObject): string {
  try {
    return Buffer.from(signDriver(alg).encode(key)).toString('base64url')
  } catch (error) {
    if (error instanceof CryptoRefusal) throw error
    throw new CryptoRefusal('signing.longLived', `The key is not a ${alg} key.`)
  }
}

/** The public key a key record carries; refuses a key that is not of the record's algorithm. */
export function decodePublicKey(record: KeyRecord): KeyObject {
  try {
    return signDriver(record.alg).decode(Buffer.from(record.pub, 'base64url'))
  } catch (error) {
    if (error instanceof CryptoRefusal) throw error
    const sentence = `The public key of ${record.kid} is not a ${record.alg} key.`
    throw new CryptoRefusal('signing.longLived', sentence, record.kid)
  }
}

/** A SigningKey over a private KeyObject held in this process; its key id is derived from its public key. */
export function localSigningKey(
  alg: string,
  privateKey: KeyObject,
  generation: string,
): SigningKey {
  const driver = signDriver(alg)
  const kid = keyIdOf(alg, driver.encode(privateKey))
  return { kid, alg, generation, sign: (data) => Promise.resolve(driver.sign(privateKey, data)) }
}

/* eslint-disable max-params -- deriveKey keeps the frozen FR-50 signature. */

/** The jobs of one suite (FR-50), plus signWith and verifyWith for the two-lock rule. */
export interface CryptoJobs {
  signWith: (job: Job, key: SigningKey, payload: Uint8Array) => Promise<Signature>
  verifyWith: (job: Job, record: KeyRecord, signed: { payload: Uint8Array; sig: Signature }) => void
  signRequest: (key: SigningKey, payload: Uint8Array) => Promise<Signature>
  verifyRequest: (key: KeyRecord, payload: Uint8Array, sig: Signature) => void
  seal: (key: SecretKeyRef, plaintext: Uint8Array, context: Uint8Array) => Uint8Array
  open: (
    keys: (kid: string) => SecretKeyRef | undefined,
    sealed: Uint8Array,
    context: Uint8Array,
  ) => Opened
  mac: (key: SecretKeyRef, message: Uint8Array) => Uint8Array
  keyedDigest: (key: SecretKeyRef, message: Uint8Array) => Uint8Array
  deriveKey: (secret: SecretKeyRef, salt: Uint8Array, info: string, n: number) => Uint8Array
  digest: (message: Uint8Array) => Uint8Array
}

/* eslint-enable max-params */

export { jobsFor } from './jobs.js'
