/**
 * The signer contract (ruling Q1): release code signs through a Signer and never holds a key file path or key bytes.
 * A Signer is the test key on the laptop, the external presence helper, or any later signer that keeps this shape.
 * signEnvelopeWith makes one DSSE envelope with one signature per signer over the exact PAE bytes. A long-lived
 * record is signed with both locks of one key generation (FR-48): the same envelope, one signature per lock, and it
 * verifies only when that generation's every lock passes (FR-49). A presence helper keeps its one device lock (C4).
 */
import { shippedTwoLock } from '../crypto/twolock.js'

export { keyRecordOf, lockSigningKey, newLockKey } from '../crypto/twolock.js'
import type { KeyRecord, SigningKey as LockKey } from '../crypto/types.js'
import { pae } from './dsse.js'
import { signUnder } from './keys.js'
import type { Envelope, PayloadType, SigningKey } from './types.js'

/**
 * The schemes a Signer signs with: ECDSA P-256 over SHA-256, RSA PKCS1 v1.5 with a 2048-bit key over SHA-256, or
 * ML-DSA-65, the second lock of a long-lived record.
 */
export type SignerScheme = 'ecdsa-p256-sha256' | 'rsa-pkcs1v15-sha256' | 'ml-dsa-65'

/** One signer: its key id, its scheme, whether every signature needs the person present, and how it signs PAE bytes. */
export interface Signer {
  readonly keyid: string
  readonly scheme: SignerScheme
  readonly presence: boolean
  sign(pae: Uint8Array): Promise<Uint8Array>
}

const MAX_SIGNERS = 8

const signersProblem = (signers: readonly Signer[]): string | undefined => {
  if (signers.length === 0)
    return 'No signer was given; pass at least one Signer to sign the envelope.'
  if (signers.length > MAX_SIGNERS)
    return `${String(signers.length)} signers were given; an envelope holds at most ${String(MAX_SIGNERS)} signatures, so sign with fewer.`
  const ids = new Set(signers.map((one) => one.keyid))
  if (ids.size !== signers.length)
    return 'Two signers share one key id; a key signs an envelope once, so pass each key one time.'
  return undefined
}

/**
 * Signs the exact payload bytes with every signer, in the order given, into one DSSE envelope. Each signature is over
 * PAE(payloadType, payload). Refuses no signer, more than eight and two signers with one key id.
 */
export const signEnvelopeWith = async (
  payloadType: PayloadType,
  payload: Uint8Array,
  signers: readonly Signer[],
): Promise<Envelope> => {
  const problem = signersProblem(signers)
  if (problem !== undefined) throw new Error(problem)
  const signed = pae(payloadType, payload)
  const signatures = []
  for (const signer of signers) {
    const sig = await signer.sign(signed)
    signatures.push({ keyid: signer.keyid, sig: Buffer.from(sig).toString('base64') })
  }
  return { payloadType, payload: Buffer.from(payload).toString('base64'), signatures }
}

const schemeOf = (key: SigningKey): SignerScheme => {
  if (key.scheme === 'ecdsa-p256-sha256') return 'ecdsa-p256-sha256'
  if (key.scheme === 'rsa-pkcs1v15-sha256') return 'rsa-pkcs1v15-sha256'
  throw new Error(
    `A Signer signs with ecdsa-p256-sha256 or RSA PKCS1 v1.5, not ${key.scheme}; use a P-256 key or an RSA PKCS1 key.`,
  )
}

/**
 * A Signer over a private key held in memory, for KeyObject callers such as the test kits. presence is false: the key
 * signs without asking anyone.
 */
export const keySigner = (key: SigningKey): Signer => {
  const scheme = schemeOf(key)
  return {
    keyid: key.keyid,
    scheme,
    presence: false,
    sign: (bytes) => Promise.resolve(new Uint8Array(signUnder(key, Buffer.from(bytes)))),
  }
}

/**
 * Signs a long-lived record with every lock of one key generation into one DSSE envelope: one signature per algorithm
 * the suite's signing.longLived names, over the exact PAE bytes. Refuses a generation missing a lock.
 */
export const signLongLivedEnvelope = async (
  payloadType: PayloadType,
  payload: Uint8Array,
  generation: LockKey[],
): Promise<Envelope> => {
  const signatures = await shippedTwoLock().signLongLived(generation, pae(payloadType, payload))
  return { payloadType, payload: Buffer.from(payload).toString('base64'), signatures }
}

/**
 * Verifies a long-lived envelope under the two-lock rule against the key records: the generation whose every lock
 * passes and the payload bytes. Throws a CryptoRefusal otherwise; the envelope's own words never lower the rule.
 */
export const verifyLongLivedEnvelope = (
  envelope: Envelope,
  keys: KeyRecord[],
  now?: Date,
): { generation: string; payload: Uint8Array } => {
  const payload = new Uint8Array(Buffer.from(envelope.payload, 'base64'))
  const signed = pae(envelope.payloadType, payload)
  const sigs = envelope.signatures
  const { generation } = shippedTwoLock().verify({
    keys,
    payload: signed,
    sigs,
    ...(now && { now }),
  })
  return { generation, payload }
}

/** A Signer over one lock key of a generation, so signEnvelopeWith can carry it beside the others. */
export const lockSigner = (key: LockKey): Signer => ({
  keyid: key.kid,
  scheme: lockScheme(key.alg),
  presence: false,
  sign: (bytes) => key.sign(bytes),
})

const lockScheme = (alg: string): SignerScheme => {
  if (alg === 'ecdsa-p256-sha256' || alg === 'ml-dsa-65') return alg
  throw new Error(`A lock signs with ecdsa-p256-sha256 or ml-dsa-65, not ${alg}.`)
}
