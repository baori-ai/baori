/**
 * DSSE envelopes in a Sigstore bundle v0.3 with a public-key hint, the file a release, a trust policy and an approval
 * statement travel in (release.sigstore.json). The bundle names the key only by its hint; a verifier takes the key from
 * its own trusted set, never from the bundle.
 */
import { BUNDLE_V03_MEDIA_TYPE, bundleToJSON, type Bundle } from '@sigstore/bundle'

import { strictBase64 } from './dsse.js'
import { payloadTypes } from './names.js'
import type { Envelope, PayloadType } from './types.js'

const NOT_A_BUNDLE =
  'The input is not a Sigstore bundle v0.3 holding a DSSE envelope with a public-key hint; write it with dsseBundleOf.'

const bytesOf = (value: string): Buffer => {
  const bytes = strictBase64(value)
  if (bytes === undefined)
    throw new Error('The envelope holds a value that is not standard base64; sign it again.')
  return bytes
}

/** Writes an envelope as the exact bytes of a Sigstore bundle v0.3 whose verification material is the key hint. */
export const dsseBundleOf = (envelope: Envelope, publicKeyHint: string): Uint8Array => {
  const bundle: Bundle = {
    mediaType: BUNDLE_V03_MEDIA_TYPE,
    verificationMaterial: {
      content: { $case: 'publicKey', publicKey: { hint: publicKeyHint } },
      tlogEntries: [],
      timestampVerificationData: { rfc3161Timestamps: [] },
    },
    content: {
      $case: 'dsseEnvelope',
      dsseEnvelope: {
        payloadType: envelope.payloadType,
        payload: bytesOf(envelope.payload),
        signatures: envelope.signatures.map((one) => ({ keyid: one.keyid, sig: bytesOf(one.sig) })),
      },
    },
  }
  return new TextEncoder().encode(JSON.stringify(bundleToJSON(bundle)))
}

type Node = Record<string, unknown>

const nodeOf = (value: unknown): Node | undefined =>
  typeof value === 'object' && value !== null && !Array.isArray(value) ? (value as Node) : undefined

const jsonOf = (raw: Uint8Array): Node | undefined => {
  try {
    return nodeOf(JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(raw)))
  } catch {
    return undefined
  }
}

const isPayloadType = (value: unknown): value is PayloadType =>
  (payloadTypes as readonly unknown[]).includes(value)

const signatureOf = (value: unknown): { keyid: string; sig: string } | undefined => {
  const one = nodeOf(value)
  const sig = one?.sig
  const keyid = one?.keyid ?? ''
  if (typeof keyid !== 'string' || strictBase64(sig) === undefined) return undefined
  return { keyid, sig: sig as string }
}

/** The DSSE envelope inside a bundle node: a known payload type, a base64 payload and one to eight signatures. */
const envelopeIn = (dsse: Node | undefined): Envelope | undefined => {
  const signatures = Array.isArray(dsse?.signatures) ? dsse.signatures.map(signatureOf) : []
  const fits = signatures.length > 0 && signatures.length <= 8 && !signatures.includes(undefined)
  if (!fits || strictBase64(dsse?.payload) === undefined || !isPayloadType(dsse?.payloadType))
    return undefined
  return {
    payloadType: dsse.payloadType,
    payload: dsse.payload as string,
    signatures: signatures as { keyid: string; sig: string }[],
  }
}

/**
 * Reads the DSSE envelope out of the exact bytes of a Sigstore bundle v0.3 with a public-key hint. The envelope may
 * hold up to eight signatures, one per co-signer, which stock Sigstore bundles do not allow, so the bundle is read
 * here rather than by @sigstore/bundle. Throws with a sentence that says the fix for anything else; it never
 * verifies a signature, which verifyEnvelope does next.
 */
export const envelopeOfBundle = (raw: Uint8Array): Envelope => {
  const bundle = jsonOf(raw)
  const hint = nodeOf(nodeOf(bundle?.verificationMaterial)?.publicKey)?.hint
  const envelope = envelopeIn(nodeOf(bundle?.dsseEnvelope))
  if (
    bundle?.mediaType !== BUNDLE_V03_MEDIA_TYPE ||
    typeof hint !== 'string' ||
    envelope === undefined
  )
    throw new Error(NOT_A_BUNDLE)
  return envelope
}
