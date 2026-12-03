/**
 * Signing and verifying a config version exactly as a release is signed: the checked document's exact bytes go into
 * one DSSE envelope through the Signer seam, under the config-version payload type. Wrap the envelope with
 * dsseBundleOf(envelope, signer.keyid) from @baori/contract/signing for the bundle a release travels in; this file
 * imports no Sigstore code, so the package root stays free of it.
 *
 * Verifying is not acceptance. verifyConfigVersion checks the payload type, the signature and the document only: it
 * does not stop a replayed version, an older version sent again, a version for another agent or environment, or a
 * version out of order. The road checks agent, environment, sequence and previous before it applies one.
 */
import { digestOf, strictBase64, verifyEnvelope } from '../signing/dsse.js'
import { refusalOf } from '../signing/refusal.js'
import { signEnvelopeWith, type Signer } from '../signing/signer.js'
import type { Envelope, PublicKeyRef, RefusalCode } from '../signing/types.js'
import type * as T from '../types.js'
import {
  checkConfigVersion,
  readConfigVersion,
  type SettingsProblem,
  type SettingsProblemCode,
} from './documents.js'

/** The payload type a config version is signed under; a release verifier refuses it and this one refuses a release. */
export const configVersionPayloadType = 'application/vnd.baori.config-version.v1+json'

const BUNDLE_MEDIA_TYPE = 'application/vnd.dev.sigstore.bundle.v0.3+json'

/** Why a config version was not signed or not verified: a signature refusal code or a settings problem code. */
export type ConfigVersionRefusalCode = RefusalCode | SettingsProblemCode

/** A refusal with its stable code, a sentence that says the fix, and every document problem found. */
export interface ConfigVersionRefusal {
  ok: false
  code: ConfigVersionRefusalCode
  sentence: string
  problems: SettingsProblem[]
}

/** A signed config version: the envelope and the exact payload bytes it signs. */
export type ConfigVersionSigned =
  { ok: true; envelope: Envelope; bytes: Uint8Array } | ConfigVersionRefusal

/** A verified config version: the document read from the exact signed bytes, those bytes and the key that signed. */
export type ConfigVersionVerified =
  { ok: true; value: T.ConfigVersion; bytes: Uint8Array; keyid: string } | ConfigVersionRefusal

const unreadable: SettingsProblem = {
  code: 'settings-shape',
  path: '',
  message: 'Write the config version as config-version.json describes.',
}

const refusedBy = (problems: SettingsProblem[]): ConfigVersionRefusal => {
  const [first = unreadable] = problems
  return { ok: false, code: first.code, sentence: first.message, problems }
}

const jsonOf = (text: string): unknown => {
  try {
    return JSON.parse(text)
  } catch {
    return undefined
  }
}

const signatureRefusal = (code: RefusalCode): ConfigVersionRefusal => ({
  ok: false,
  ...refusalOf(code),
  problems: [],
})

/**
 * Signs a config version with every signer, after checkConfigVersion accepts it; a document that fails the check is
 * refused with the check's code and sentence before any signer is called. The signed bytes are the document's
 * JSON text, and the check runs on those exact bytes read back, so what is checked is what is signed.
 */
export async function signConfigVersion(
  configVersion: unknown,
  signers: readonly Signer[],
): Promise<ConfigVersionSigned> {
  const bytes = new TextEncoder().encode(JSON.stringify(configVersion))
  const checked = checkConfigVersion(jsonOf(new TextDecoder().decode(bytes)))
  if (!checked.ok) return refusedBy(checked.problems)
  const envelope = await signEnvelopeWith(configVersionPayloadType, bytes, signers)
  return { ok: true, envelope, bytes }
}

/** The envelope text inside a Sigstore bundle v0.3, or the input as it is when it is not a bundle. */
const envelopeText = (raw: Uint8Array | string | Envelope): Uint8Array | string => {
  if (typeof raw === 'object' && !(raw instanceof Uint8Array)) return JSON.stringify(raw)
  const text = typeof raw === 'string' ? raw : Buffer.from(raw).toString('utf8')
  const bundle = jsonOf(text) as { mediaType?: unknown; dsseEnvelope?: unknown } | null | undefined
  if (bundle?.mediaType !== BUNDLE_MEDIA_TYPE) return raw
  return JSON.stringify(bundle.dsseEnvelope ?? null)
}

/**
 * Verifies a signed config version, given as a DSSE envelope or the Sigstore bundle holding one: the payload type
 * first (a release is wrong-payload-type), then the signature against the trusted keys, then readConfigVersion on
 * the exact signed bytes. Returns the document or a refusal with a stable code. It does not stop a replayed or
 * out-of-order version: the road checks sequence and previous.
 */
export async function verifyConfigVersion(
  bundleOrEnvelope: Uint8Array | string | Envelope,
  keys: readonly PublicKeyRef[],
): Promise<ConfigVersionVerified> {
  const verified = await verifyEnvelope<unknown>(envelopeText(bundleOrEnvelope), {
    payloadType: configVersionPayloadType,
    keys: [...keys],
  })
  if (!verified.ok) return signatureRefusal(verified.refusal.code)
  const read = readConfigVersion(verified.payload)
  if (!read.ok) return refusedBy(read.problems)
  return { ok: true, value: read.value, bytes: verified.bytes, keyid: verified.keyid }
}

/**
 * The previous digest of the next config version: SHA-256 over the previous version's signed payload bytes, written
 * sha256:<64 lowercase hex>. Give the exact payload bytes, or the previous envelope, whose payload is decoded and
 * never re-serialised.
 */
export function previousDigestOf(previous: Uint8Array | Envelope): string {
  if (previous instanceof Uint8Array) return digestOf(previous)
  const bytes = strictBase64(previous.payload)
  if (bytes === undefined)
    throw new Error(
      'The previous envelope payload is not standard base64; give the previous version as it was signed.',
    )
  return digestOf(bytes)
}
