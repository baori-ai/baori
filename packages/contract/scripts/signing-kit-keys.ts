/**
 * The key part of the signing kit generator: a test key's spec in conformance/signing/cases.json, how a missing key
 * is made, and the PEM text its key entry carries, which may be bent on purpose to prove a refusal. It also makes the
 * lock test keys of the locks section, their key records (FR-48) and their signatures, for lock-kits.ts.
 */
import * as crypto from 'node:crypto'

import { keyIdOf, signDriver } from '../src/crypto/registry.js'
import { keyRecordOf } from '../src/crypto/twolock.js'
import type { KeyRecord } from '../src/crypto/types.js'
import { pae, type SignatureScheme } from '../src/signing/index.js'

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

/** One lock test key: its algorithm, generation and dates; an unpublished key has no key record. */
export interface LockSpec {
  alg: string
  generation: string
  valid_from: string
  valid_to?: string
  unpublished?: boolean
}

/** A lock test key with its spec, its private key and its key record. */
export type Lock = LockSpec & { name: string; key: crypto.KeyObject; record: KeyRecord }

/** Makes a new private key for a lock spec; ed25519 is a key of an algorithm the suite does not know. */
export const makeLockKey = (spec: LockSpec): crypto.KeyObject =>
  spec.alg === 'ed25519'
    ? crypto.generateKeyPairSync('ed25519').privateKey
    : signDriver(spec.alg).newKey().privateKey

/** The PKIX (SPKI) DER of a key's public half. */
export const spkiOf = (key: crypto.KeyObject): Buffer =>
  crypto.createPublicKey(key).export({ format: 'der', type: 'spki' })

/** The key record (FR-48) of a lock test key. */
export function recordOf(spec: LockSpec, key: crypto.KeyObject): KeyRecord {
  const dates = {
    generation: spec.generation,
    validFrom: spec.valid_from,
    ...(spec.valid_to !== undefined && { validTo: spec.valid_to }),
  }
  if (spec.alg !== 'ed25519') return keyRecordOf(spec.alg, key, dates)
  const spki = spkiOf(key)
  const alg = spec.alg as KeyRecord['alg']
  return { kid: keyIdOf(spec.alg, spki), alg, pub: spki.toString('base64url'), ...dates }
}

/** Signs bytes with a lock test key under its own algorithm. */
export const signBy = (lock: Lock, data: Uint8Array): Uint8Array =>
  lock.alg === 'ed25519'
    ? crypto.sign(null, data, lock.key)
    : signDriver(lock.alg).sign(lock.key, data)

/** A secret key object over test bytes, for the enrolment proof. */
export const secretOf = (bytes: Uint8Array): crypto.KeyObject => crypto.createSecretKey(bytes)

/* The two-lock and request vectors of lock-kits.ts. */

/** A hand-written vector case. */
export type Source = Record<string, unknown> & { name: string }
export type RequestSource = Source & { key: string; flip?: boolean }
export interface TwoLockSource extends Source {
  payload_type: string
  sigs: string[]
  payload?: Record<string, unknown>
  tamper_payload?: boolean
}
type LockOf = (name: string) => Lock

/** The time every two-lock case verifies at. */
export const NOW = '2026-12-08T00:00:00Z'

export const b64 = (bytes: Uint8Array): string => Buffer.from(bytes).toString('base64')
export const flipped = (bytes: Uint8Array): Uint8Array => {
  const copy = Buffer.from(bytes)
  copy[2] = (copy[2] ?? 0) ^ 1
  return copy
}
export /** The hand-written fields a vector keeps: every field but the recipe ones. */
const kept = (one: Source, recipe: string[]): Source =>
  Object.fromEntries(Object.entries(one).filter(([field]) => !recipe.includes(field))) as Source

export function twoLockCase(one: TwoLockSource, lockOf: LockOf): Source {
  const payload = Buffer.from(JSON.stringify({ case: one.name, ...one.payload }))
  const signed = pae(one.payload_type, payload)
  const signatures = one.sigs.map((entry) => {
    const [name = '', how] = entry.split(':')
    const lock = lockOf(name)
    const sig = signBy(lock, signed)
    return { keyid: lock.record.kid, sig: b64(how === 'flip' ? flipped(sig) : sig) }
  })
  const sent = one.tamper_payload === true ? flipped(payload) : payload
  const envelope = { payloadType: one.payload_type, payload: b64(sent), signatures }
  return { ...kept(one, ['sigs', 'payload', 'tamper_payload']), now: NOW, envelope }
}

export function requestCase(one: RequestSource, lockOf: LockOf): Source {
  const lock = lockOf(one.key)
  const payload = Buffer.from(`request ${one.name}`)
  const sig = signBy(lock, payload)
  const signature = { keyid: lock.record.kid, sig: b64(one.flip === true ? flipped(sig) : sig) }
  return {
    ...kept(one, ['key', 'flip']),
    kid: lock.record.kid,
    payload: b64(payload),
    sig: signature,
  }
}
