/**
 * Trust material. Trusted keys: a P-256 key or an RSA key of at least 2048 bits, each with the scheme its key entry
 * declares; the declared scheme alone picks the algorithm and nothing in an envelope can choose it. The trusted root
 * file, trust/sigstore-trusted-root.json: its serial, which only rises, its expiry, the keys that may sign the next
 * root and the Sigstore trusted root itself; one file serves every keyless check.
 */
import { constants, createHash, createPublicKey, sign, verify, type KeyObject } from 'node:crypto'

import { refuse } from './refusal.js'
import {
  signatureSchemes,
  type PublicKeyRef,
  type Refusal,
  type SignatureScheme,
  type SigningKey,
  type TrustedRootRef,
} from './types.js'

/** A trusted key after its checks: its id, its declared scheme and the parsed public key. */
export interface TrustedKey {
  keyid: string
  scheme: SignatureScheme
  key: KeyObject
}

/** The trusted keys by keyid, or the refusal of the first key that is not supported. */
export type KeySetResult =
  { ok: true; keys: ReadonlyMap<string, TrustedKey> } | { ok: false; refusal: Refusal }

const MIN_RSA_BITS = 2048

const ALGORITHM_SCHEMES: Readonly<Record<string, SignatureScheme>> = {
  'ecdsa-p256-sha256': 'ecdsa-p256-sha256',
  'rsa-2048-pss-sha256': 'rsa-pss-sha256',
  'rsa-2048-pkcs1-sha256': 'rsa-pkcs1v15-sha256',
}

/**
 * The signature scheme of a trust-policy key algorithm label, or undefined for a label this build does not know. The
 * one place a trust-policy label becomes a common.json signatureScheme.
 */
export const schemeOfAlgorithm = (label: string): SignatureScheme | undefined =>
  Object.hasOwn(ALGORITHM_SCHEMES, label) ? ALGORITHM_SCHEMES[label] : undefined

const isScheme = (value: unknown): value is SignatureScheme =>
  (signatureSchemes as readonly unknown[]).includes(value)

/** Whether a key fits a declared scheme: P-256 for ecdsa-p256-sha256, RSA of at least 2048 bits for the RSA schemes. */
export const keyFits = (key: KeyObject, scheme: SignatureScheme): boolean => {
  const details = key.asymmetricKeyDetails ?? {}
  if (scheme === 'ecdsa-p256-sha256') {
    return key.asymmetricKeyType === 'ec' && details.namedCurve === 'prime256v1'
  }
  return key.asymmetricKeyType === 'rsa' && (details.modulusLength ?? 0) >= MIN_RSA_BITS
}

/** Exactly one PUBLIC KEY block with only whitespace after its END line, as Go's KeyFromPEM requires. */
const ONE_PEM_BLOCK =
  /^-----BEGIN PUBLIC KEY-----\r?\n[A-Za-z0-9+/=\r\n]+-----END PUBLIC KEY-----\s*$/u

const parsePublic = (pem: string): KeyObject | undefined => {
  if (!ONE_PEM_BLOCK.test(pem)) return undefined
  try {
    return createPublicKey({ key: pem, format: 'pem' })
  } catch {
    return undefined
  }
}

/** Checks one key entry; a key outside P-256 and RSA-2048 or a scheme that does not fit it is not trusted. */
export const trustKey = (ref: PublicKeyRef): TrustedKey | undefined => {
  if (!isScheme(ref.scheme) || typeof ref.publicKeyPem !== 'string') return undefined
  const key = parsePublic(ref.publicKeyPem)
  if (key === undefined || !keyFits(key, ref.scheme)) return undefined
  return { keyid: ref.keyid, scheme: ref.scheme, key }
}

/** Builds a key set; one unsupported key or a keyid named twice refuses the whole set with unsupported-key. */
export const keySet = (refs: readonly PublicKeyRef[]): KeySetResult => {
  const keys = new Map<string, TrustedKey>()
  for (const ref of refs) {
    const trusted = trustKey(ref)
    if (trusted === undefined || keys.has(trusted.keyid)) return refuse('unsupported-key')
    keys.set(trusted.keyid, trusted)
  }
  return { ok: true, keys }
}

const pss = {
  padding: constants.RSA_PKCS1_PSS_PADDING,
  saltLength: constants.RSA_PSS_SALTLEN_DIGEST,
}

const verifyEcdsa = (key: KeyObject, data: Buffer, sig: Buffer): boolean => {
  if (verify('sha256', data, { key, dsaEncoding: 'der' }, sig)) return true
  return sig.length === 64 && verify('sha256', data, { key, dsaEncoding: 'ieee-p1363' }, sig)
}

const verifyScheme = (trusted: TrustedKey, data: Buffer, sig: Buffer): boolean => {
  switch (trusted.scheme) {
    case 'ecdsa-p256-sha256':
      return verifyEcdsa(trusted.key, data, sig)
    case 'rsa-pkcs1v15-sha256':
      return verify('sha256', data, { key: trusted.key, padding: constants.RSA_PKCS1_PADDING }, sig)
    case 'rsa-pss-sha256':
      return verify('sha256', data, { key: trusted.key, ...pss }, sig)
  }
}

/** Verifies a signature over the data under the trusted key's declared scheme only; never throws. */
export const verifyUnder = (trusted: TrustedKey, data: Buffer, sig: Buffer): boolean => {
  try {
    return verifyScheme(trusted, data, sig)
  } catch {
    return false
  }
}

/** Signs the data under the signing key's declared scheme: ECDSA in ASN.1 DER, RSA PKCS1 v1.5 or PSS. */
export const signUnder = (key: SigningKey, data: Buffer): Buffer => {
  switch (key.scheme) {
    case 'ecdsa-p256-sha256':
      return sign('sha256', data, { key: key.privateKey, dsaEncoding: 'der' })
    case 'rsa-pkcs1v15-sha256':
      return sign('sha256', data, { key: key.privateKey, padding: constants.RSA_PKCS1_PADDING })
    case 'rsa-pss-sha256':
      return sign('sha256', data, { key: key.privateKey, ...pss })
  }
}

/** A trusted root read from its exact bytes. */
export interface LoadedRoot extends TrustedRootRef {
  signers: PublicKeyRef[]
  sigstore: Record<string, unknown>
  bytes: Uint8Array
}

/** A root that is in force or newly accepted, or the refusal. */
export type RootResult = { ok: true; root: LoadedRoot } | { ok: false; refusal: Refusal }

const UTC = /^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}([.][0-9]{1,9})?Z$/u

const isObject = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const signerOf = (entry: unknown): PublicKeyRef | undefined => {
  if (!isObject(entry)) return undefined
  const { keyid, scheme, public_key: publicKeyPem } = entry
  if (typeof keyid !== 'string' || typeof scheme !== 'string' || typeof publicKeyPem !== 'string')
    return undefined
  return { keyid, scheme: scheme as SignatureScheme, publicKeyPem }
}

const parseRoot = (value: unknown): Omit<LoadedRoot, 'digest' | 'bytes'> | undefined => {
  if (!isObject(value)) return undefined
  const { serial, expires_at: expiresAt, signers, sigstore_trusted_root: sigstore } = value
  if (!Number.isSafeInteger(serial) || (serial as number) < 1 || !isObject(sigstore))
    return undefined
  if (typeof expiresAt !== 'string' || !UTC.test(expiresAt) || Number.isNaN(Date.parse(expiresAt)))
    return undefined
  const keys = Array.isArray(signers) ? signers.map(signerOf) : [undefined]
  if (keys.some((key) => key === undefined)) return undefined
  return {
    serial: serial as number,
    expires_at: expiresAt,
    signers: keys as PublicKeyRef[],
    sigstore,
  }
}

/** Reads a trusted root file from its exact bytes; one that cannot be read is trusted-root-expired, so it fails closed. */
export const loadTrustedRoot = (raw: Uint8Array): RootResult => {
  let parsed
  try {
    parsed = parseRoot(JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(raw)))
  } catch {
    parsed = undefined
  }
  if (parsed === undefined) return refuse('trusted-root-expired')
  const digest = `sha256:${createHash('sha256').update(raw).digest('hex')}`
  return { ok: true, root: { ...parsed, digest, bytes: new Uint8Array(raw) } }
}

/** The reference desired state carries for a root: serial, expiry and the digest of its exact bytes. */
export const trustedRootRef = (root: LoadedRoot): TrustedRootRef => ({
  serial: root.serial,
  expires_at: root.expires_at,
  digest: root.digest,
})

/** The root in force: the persisted root unless the shipped one has a strictly higher serial; never reset lower. */
export const rootInForce = (shipped: LoadedRoot, persisted?: LoadedRoot): LoadedRoot =>
  persisted !== undefined && persisted.serial >= shipped.serial ? persisted : shipped

/** Whether the root is past its expiry at now; exactly at expires_at it still holds. */
export const rootExpired = (root: LoadedRoot, now: Date): boolean =>
  now.getTime() > Date.parse(root.expires_at)

const RENEW_DAYS = 90
const DAY_MS = 86_400_000

/** Whether a shipped root is due for renewal: it expires within 90 days of now, so CI fails before it lapses. */
export const rootDueForRenewal = (root: LoadedRoot, now: Date): boolean =>
  Date.parse(root.expires_at) - now.getTime() < RENEW_DAYS * DAY_MS
