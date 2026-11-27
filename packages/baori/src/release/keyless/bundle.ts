/**
 * The DSSE envelope Rekor logs and the Sigstore bundle v0.3 the keyless signer hands back: the leaf certificate (its
 * SCT inside), the log entry with its signed entry timestamp, inclusion proof and checkpoint, and the envelope with
 * its one signature. Written in the protobuf JSON form @sigstore/bundle and sigstore-go read.
 */
import type { X509Certificate } from 'node:crypto'

import type { PayloadType } from '@baori/contract/signing'

import type { TlogEntry } from './rekor.js'

/** The media type of a Sigstore bundle v0.3. */
const bundleType = 'application/vnd.dev.sigstore.bundle.v0.3+json'

/** One DSSE signature over a payload, before it is logged. */
export interface Signed {
  readonly payloadType: PayloadType
  readonly payload: Uint8Array
  readonly sig: Uint8Array
}

/** The bundle bytes of one logged signature. */
export const bundleOf = (
  { payloadType, payload, sig }: Signed,
  leaf: X509Certificate,
  entry: TlogEntry,
): Uint8Array => {
  const bundle = {
    mediaType: bundleType,
    verificationMaterial: {
      certificate: { rawBytes: leaf.raw.toString('base64') },
      tlogEntries: [entry],
      timestampVerificationData: { rfc3161Timestamps: [] },
    },
    dsseEnvelope: {
      payload: Buffer.from(payload).toString('base64'),
      payloadType,
      signatures: [{ sig: Buffer.from(sig).toString('base64'), keyid: '' }],
    },
  }
  return new TextEncoder().encode(JSON.stringify(bundle))
}

/** The envelope JSON Rekor logs for one signature. */
export const envelopeOf = ({ payloadType, payload, sig }: Signed): string =>
  JSON.stringify({
    payloadType,
    payload: Buffer.from(payload).toString('base64'),
    signatures: [{ keyid: '', sig: Buffer.from(sig).toString('base64') }],
  })
