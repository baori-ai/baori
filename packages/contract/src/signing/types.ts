/**
 * The TypeScript signing seam: the DSSE envelope, trusted keys, keyless identities, the trusted root reference,
 * verify options, refusals and the verify result. The payload types, refusal codes and schemes are the enums of
 * schema/common.json; test/common.test.ts fails when a list here differs from common.json by one value or by order.
 */
import type { KeyObject } from 'node:crypto'

/** $defs.payloadType of schema/common.json, in its order. */
export const payloadTypes = [
  'application/vnd.baori.release.v1+json',
  'application/vnd.baori.trust-policy.v1+json',
  'application/vnd.baori.receipt.v1+json',
  'application/vnd.baori.c9.desired-state.v1+json',
  'application/vnd.baori.c9.permission-snapshot.v1+json',
  'application/vnd.baori.c9.calls-list.v1+json',
  'application/vnd.baori.c9.sync-call.v1+json',
  'application/vnd.baori.c9.observed-state.v1+json',
  'application/vnd.baori.c9.key-rotation.v1+json',
  'application/vnd.baori.c9.trusted-root.v1+json',
  'application/vnd.baori.c9.identity-statement.v1+json',
  'application/vnd.baori.c9.confirmation.v1+json',
] as const

/** $defs.signatureRefusal of schema/common.json, in its order. */
export const refusalCodes = [
  'wrong-key',
  'changed-bytes',
  'wrong-payload-type',
  'trusted-root-expired',
  'trusted-root-older',
  'identity-name-only',
  'identity-mismatch',
  'unsupported-key',
  'malformed-envelope',
  'jws-refused',
] as const

/** $defs.signatureScheme of schema/common.json, in its order. */
export const signatureSchemes = [
  'ecdsa-p256-sha256',
  'rsa-pkcs1v15-sha256',
  'rsa-pss-sha256',
] as const

/** The payload type of one signed document. */
export type PayloadType = (typeof payloadTypes)[number]

/** Why a signature check refused a document. */
export type RefusalCode = (typeof refusalCodes)[number]

/** How a trusted key signs; only the key entry declares it, never the envelope. */
export type SignatureScheme = (typeof signatureSchemes)[number]

/** The Fulcio certificate extension naming the source repository by its stable id. */
export const fulcioSourceRepositoryIdentifier = '1.3.6.1.4.1.57264.1.15'

/** The Fulcio certificate extension naming the source repository owner by its stable id. */
export const fulcioSourceRepositoryOwnerIdentifier = '1.3.6.1.4.1.57264.1.17'

/** One DSSE signature: the keyid of the trusted key and the base64 signature over the PAE bytes. */
export interface Signature {
  keyid: string
  sig: string
}

/** A DSSE envelope: payload is the standard base64 of the exact signed bytes. */
export interface Envelope {
  payloadType: PayloadType
  payload: string
  signatures: Signature[]
}

/** A trusted public key: a P-256 or RSA key of at least 2048 bits as SPKI PEM, with the scheme it declares. */
export interface PublicKeyRef {
  keyid: string
  scheme: SignatureScheme
  publicKeyPem: string
}

/** A private key that signs under its declared scheme. */
export interface SigningKey {
  keyid: string
  scheme: SignatureScheme
  privateKey: KeyObject
}

/**
 * A keyless signer, matched exactly: the OIDC issuer, the certificate subject URI and every pinned claim by Fulcio
 * OID. A pin names fulcioSourceRepositoryIdentifier and fulcioSourceRepositoryOwnerIdentifier; no prefix or pattern
 * match exists.
 */
export interface KeylessIdentity {
  issuer: string
  subjectUri: string
  claims: Record<string, string>
}

/** The Sigstore trusted root in force: its serial, which only rises, its expiry and the digest of its bytes. */
export interface TrustedRootRef {
  serial: number
  expires_at: string
  digest: string
}

/** What a verify call expects: the payload type, then the trusted keys or the keyless identity and trusted root. */
export interface VerifyOptions {
  payloadType: PayloadType
  keys?: PublicKeyRef[]
  keyless?: { identity: KeylessIdentity; trustedRoot: Uint8Array }
  now?: Date
}

/** A refusal: its code and a sentence that says the fix, with no key material, payload bytes or internal path. */
export interface Refusal {
  code: RefusalCode
  sentence: string
}

/** A verify result: the parsed payload and its exact bytes after every check passed, or the refusal. */
export type Verified<T> =
  { ok: true; payload: T; bytes: Uint8Array; keyid: string } | { ok: false; refusal: Refusal }

/** Builds the DSSE pre-authentication encoding the signature covers. */
export type Pae = (payloadType: string, payload: Uint8Array) => Uint8Array

/** Signs the exact payload bytes into an envelope under the key's declared scheme. */
export type SignEnvelope = (
  payloadType: PayloadType,
  payload: Uint8Array,
  key: SigningKey,
) => Envelope

/** Verifies an envelope against trusted keys; returns a refusal, never throws, and parses only after it passes. */
export type VerifyEnvelope = <T>(
  raw: Uint8Array | string,
  options: VerifyOptions,
) => Promise<Verified<T>>

/** Verifies a Sigstore bundle offline against the trusted root and the pinned identity. */
export type VerifyKeyless = <T>(
  bundle: Uint8Array | string,
  options: VerifyOptions,
) => Promise<Verified<T>>
