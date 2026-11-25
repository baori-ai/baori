/**
 * Keyless Sigstore verification, offline: a DSSE Sigstore bundle is checked against the trusted root in force through
 * @sigstore/verify, then its signer must match the pinned identity exactly, then the payload is parsed.
 */
import {
  bundleFromJSON,
  isBundleWithDsseEnvelope,
  type BundleWithDsseEnvelope,
} from '@sigstore/bundle'
import { TrustedRoot } from '@sigstore/protobuf-specs'
import { Verifier, toSignedEntity, toTrustMaterial, type Signer } from '@sigstore/verify'

import { strictBase64, verifiedResult, verifyEnvelope } from './dsse.js'
import { loadTrustedRoot, rootExpired, type LoadedRoot, type RootResult } from './keys.js'
import { refuse } from './refusal.js'
import {
  fulcioSourceRepositoryIdentifier,
  fulcioSourceRepositoryOwnerIdentifier,
  type KeylessIdentity,
  type PayloadType,
  type RefusalCode,
  type Verified,
  type VerifyOptions,
} from './types.js'

const COMPACT_JWS = /^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]*\.[A-Za-z0-9_-]*$/u
const FULCIO_PREFIX = '1.3.6.1.4.1.57264.1.'
const LEGACY_FULCIO = new Set(['1', '2', '3', '4', '5', '6'].map((n) => `${FULCIO_PREFIX}${n}`))
const NAME_ONLY_IDS = [fulcioSourceRepositoryIdentifier, fulcioSourceRepositoryOwnerIdentifier]
const CHANGED = new Set(['SIGNATURE_ERROR', 'TLOG_BODY_ERROR'])

const derUtf8 = (value: Buffer): string | undefined => {
  if (value.length < 2 || value[0] !== 0x0c) return undefined
  const first = value[1] ?? 0
  const width = first < 0x80 ? 0 : first & 0x7f
  const length = width === 0 ? first : value.subarray(2, 2 + width).reduce((n, b) => n * 256 + b, 0)
  const body = value.subarray(2 + width)
  return body.length === length ? body.toString('utf8') : undefined
}

/** The Fulcio claims of a verified signer by OID: legacy claims are raw text, later ones DER UTF8String. */
export const claimsOf = (signer: Signer): Map<string, string> => {
  const claims = new Map<string, string>()
  for (const pair of signer.identity?.oids ?? []) {
    const oid = (pair.oid?.id ?? []).join('.')
    if (!oid.startsWith(FULCIO_PREFIX)) continue
    const text = LEGACY_FULCIO.has(oid) ? pair.value.toString('utf8') : derUtf8(pair.value)
    if (text !== undefined) claims.set(oid, text)
  }
  return claims
}

/**
 * Matches the signer to the pin exactly, never by prefix or pattern: issuer, subject URI and every pinned claim other
 * than 1.15 and 1.17 give identity-mismatch; a pin without 1.15 and 1.17, or a signer whose 1.15 or 1.17 differs,
 * gives identity-name-only.
 */
export const matchIdentity = (pin: KeylessIdentity, signer: Signer): RefusalCode | undefined => {
  const claims = claimsOf(signer)
  if (signer.identity?.extensions?.issuer !== pin.issuer) return 'identity-mismatch'
  if (signer.identity.subjectAlternativeName !== pin.subjectUri) return 'identity-mismatch'
  const pinned = Object.entries(pin.claims)
  if (pinned.some(([oid, value]) => !NAME_ONLY_IDS.includes(oid) && claims.get(oid) !== value)) {
    return 'identity-mismatch'
  }
  if (NAME_ONLY_IDS.some((oid) => typeof pin.claims[oid] !== 'string')) return 'identity-name-only'
  return NAME_ONLY_IDS.every((oid) => claims.get(oid) === pin.claims[oid])
    ? undefined
    : 'identity-name-only'
}

const readBundle = (raw: Uint8Array | string): BundleWithDsseEnvelope | RefusalCode => {
  const text = (typeof raw === 'string' ? raw : Buffer.from(raw).toString('utf8')).trim()
  if (COMPACT_JWS.test(text)) return 'jws-refused'
  try {
    const bundle = bundleFromJSON(JSON.parse(text))
    return isBundleWithDsseEnvelope(bundle) ? bundle : 'malformed-envelope'
  } catch {
    return 'malformed-envelope'
  }
}

const verifySigstore = (root: LoadedRoot, bundle: BundleWithDsseEnvelope): Signer | RefusalCode => {
  let material
  try {
    material = toTrustMaterial(TrustedRoot.fromJSON(root.sigstore))
  } catch {
    return 'trusted-root-expired'
  }
  try {
    return new Verifier(material, { tlogThreshold: 1, ctlogThreshold: 1 }).verify(
      toSignedEntity(bundle),
    )
  } catch (error) {
    const code = (error as { code?: unknown }).code
    return typeof code === 'string' && CHANGED.has(code) ? 'changed-bytes' : 'wrong-key'
  }
}

const keylessCheck = (
  bundle: BundleWithDsseEnvelope,
  options: VerifyOptions,
): { keyid: string } | RefusalCode => {
  if (bundle.content.dsseEnvelope.payloadType !== options.payloadType) return 'wrong-payload-type'
  const keyless = options.keyless
  if (keyless === undefined) return 'identity-name-only'
  const root = loadTrustedRoot(keyless.trustedRoot)
  if (!root.ok || rootExpired(root.root, options.now ?? new Date())) return 'trusted-root-expired'
  const signer = verifySigstore(root.root, bundle)
  if (typeof signer === 'string') return signer
  return matchIdentity(keyless.identity, signer) ?? { keyid: keyless.identity.subjectUri }
}

/**
 * Verifies a DSSE Sigstore bundle offline in this order: shape (malformed-envelope, jws-refused), payload type, the
 * trusted root expiry on the injected clock, the Sigstore checks (changed-bytes, wrong-key), the exact identity, then
 * parses. It makes no network call and never throws.
 */
export const verifyKeyless = <T>(
  bundle: Uint8Array | string,
  options: VerifyOptions,
): Promise<Verified<T>> => {
  const read = readBundle(bundle)
  if (typeof read === 'string') return Promise.resolve(refuse(read))
  const signer = keylessCheck(read, options)
  if (typeof signer === 'string') return Promise.resolve(refuse(signer))
  return Promise.resolve(
    verifiedResult<T>(Buffer.from(read.content.dsseEnvelope.payload), signer.keyid),
  )
}

const TRUSTED_ROOT_TYPE: PayloadType = 'application/vnd.baori.c9.trusted-root.v1+json'

const offeredRoot = (payload: unknown): RootResult => {
  const field =
    typeof payload === 'object' && payload !== null
      ? (payload as Record<string, unknown>).trusted_root
      : undefined
  const bytes = strictBase64(field)
  return bytes === undefined ? refuse('trusted-root-older') : loadTrustedRoot(bytes)
}

/**
 * Offers a refresh: a c9.trusted-root envelope whose payload carries the new root file as base64 of its exact bytes.
 * Not signed by a key the root in force names, or a serial not strictly higher, is trusted-root-older; an expiry not in
 * the future of now is trusted-root-expired. On a refusal the root in force stays; the caller persists an accepted one.
 */
export const refreshTrustedRoot = async (
  current: LoadedRoot,
  raw: Uint8Array | string,
  now: Date,
): Promise<RootResult> => {
  const signed = await verifyEnvelope(raw, {
    payloadType: TRUSTED_ROOT_TYPE,
    keys: current.signers,
  })
  if (!signed.ok) {
    const code = signed.refusal.code
    return refuse(
      code === 'malformed-envelope' || code === 'jws-refused' ? code : 'trusted-root-older',
    )
  }
  const offered = offeredRoot(signed.payload)
  if (!offered.ok || offered.root.serial <= current.serial) return refuse('trusted-root-older')
  if (Date.parse(offered.root.expires_at) <= now.getTime()) return refuse('trusted-root-expired')
  return offered
}
