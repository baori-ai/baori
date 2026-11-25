/**
 * The parts of the C10 chain kit generator: test keys derived from fixed names (never real keys), policies built from
 * one base, and Sigstore bundles whose signatures are reused from the committed kit when the signed bytes and key are
 * unchanged, so a second run writes the same bytes although ECDSA signatures are randomised.
 */
import * as crypto from 'node:crypto'

import {
  digestOf,
  dsseBundleOf,
  envelopeOfBundle,
  keySigner,
  pae,
  signEnvelopeWith,
  type PayloadType,
  type Signer,
  type SigningKey,
} from '../src/signing/index.js'

/** One kit key: its trust-policy key id (the digest of its SPKI DER), its SPKI DER base64 and its private key. */
export interface KitKey {
  name: string
  key_id: string
  public_key: string
  privateKey: crypto.KeyObject
}

const ORDER = BigInt('0xffffffff00000000ffffffffffffffffbce6faada7179e84f3b9cac2fc632551')
const b64u = (bytes: Buffer): string => bytes.toString('base64url')

/** A P-256 key derived from its name, so every run of the generator holds the same test keys. */
export const kitKey = (name: string): KitKey => {
  const seed = crypto.createHash('sha256').update(`baori c10 chain kit ${name}`).digest('hex')
  const scalar = (BigInt(`0x${seed}`) % (ORDER - 1n)) + 1n
  const d = Buffer.from(scalar.toString(16).padStart(64, '0'), 'hex')
  const ecdh = crypto.createECDH('prime256v1')
  ecdh.setPrivateKey(d)
  const point = ecdh.getPublicKey()
  const jwk = {
    kty: 'EC',
    crv: 'P-256',
    d: b64u(d),
    x: b64u(point.subarray(1, 33)),
    y: b64u(point.subarray(33)),
  }
  const privateKey = crypto.createPrivateKey({ key: jwk, format: 'jwk' })
  const der = crypto.createPublicKey(privateKey).export({ format: 'der', type: 'spki' })
  return { name, key_id: digestOf(der), public_key: der.toString('base64'), privateKey }
}

const signingKey = (key: KitKey): SigningKey => ({
  keyid: key.key_id,
  scheme: 'ecdsa-p256-sha256',
  privateKey: key.privateKey,
})

/** The bundles of the committed kit by payload digest and key ids, so unchanged signatures are kept. */
export type Previous = Map<string, string>

/**
 * Signs exact bytes with each key into a Sigstore bundle, reusing a committed bundle that still verifies; a new bundle
 * joins the map so two cases over the same bytes and keys share one bundle.
 */
export const bundleOf = async (
  {
    payloadType,
    bytes,
    keys,
  }: { payloadType: PayloadType; bytes: Buffer; keys: readonly KitKey[] },
  previous: Previous,
): Promise<string> => {
  const ids = keys.map((key) => key.key_id).join(',')
  const known = previous.get(`${digestOf(bytes)} ${ids}`)
  if (known !== undefined) return known
  const signers: Signer[] = keys.map((key) => keySigner(signingKey(key)))
  const envelope = await signEnvelopeWith(payloadType, bytes, signers)
  const text = new TextDecoder().decode(dsseBundleOf(envelope, keys[0]?.key_id ?? ''))
  previous.set(`${digestOf(bytes)} ${ids}`, text)
  return text
}

/** Reads the committed bundles back into the reuse map, keeping only bundles whose signatures still verify. */
export const previousOf = (bundles: readonly string[], keys: readonly KitKey[]): Previous => {
  const found = new Map<string, string>()
  for (const text of bundles) {
    const envelope = envelopeOfBundle(new TextEncoder().encode(text))
    const payload = Buffer.from(envelope.payload, 'base64')
    const signed = Buffer.from(pae(envelope.payloadType, payload))
    const verified = envelope.signatures.every((one) => {
      const key = keys.find((k) => k.key_id === one.keyid)
      return (
        key !== undefined &&
        crypto.verify('sha256', signed, key.privateKey, Buffer.from(one.sig, 'base64'))
      )
    })
    const ids = envelope.signatures.map((one) => one.keyid).join(',')
    if (verified) found.set(`${digestOf(payload)} ${ids}`, text)
  }
  return found
}

/** The exact bytes a policy or statement is signed over: compact JSON in a fixed key order. */
export const bytesOf = (document: unknown): Buffer => Buffer.from(JSON.stringify(document))
