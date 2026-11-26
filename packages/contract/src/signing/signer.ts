/**
 * The signer contract (ruling Q1): release code signs through a Signer and never holds a key file path or key bytes.
 * A Signer is the test key on the laptop, the external presence helper, or any later signer that keeps this shape.
 * signEnvelopeWith makes one DSSE envelope with one signature per signer over the exact PAE bytes.
 */
import { pae } from './dsse.js'
import { signUnder } from './keys.js'
import type { Envelope, PayloadType, SigningKey } from './types.js'

/** The schemes a Signer signs with: ECDSA P-256 over SHA-256, or RSA PKCS1 v1.5 with a 2048-bit key over SHA-256. */
export type SignerScheme = 'ecdsa-p256-sha256' | 'rsa-pkcs1v15-sha256'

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
