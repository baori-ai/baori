/**
 * Signing a release and checking what was written: the exact release.json bytes go into one DSSE envelope through the
 * Signer seam, carried in a Sigstore bundle v0.3 with the key id as its hint. The check reads the written files back:
 * C8, the payload equals release.json byte for byte, the signature verifies, and the source archive has its digest.
 */
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

import { checkRelease, type Release } from '@baori/contract'
import {
  digestOf,
  dsseBundleOf,
  envelopeOfBundle,
  signEnvelopeWith,
  verifyEnvelope,
  type PublicKeyRef,
  type Signer,
} from '@baori/contract/signing'

import { BuildError } from '../errors/BuildError.js'
import { releaseCheckFailed, releaseInputBroken, releaseSignFailed } from './release-errors.js'

/** The payload type of a release envelope. */
const releasePayloadType = 'application/vnd.baori.release.v1+json'

/** The file names of a written release. */
export const releaseFiles = {
  release: 'release.json',
  bundle: 'release.sigstore.json',
  source: 'source.tar.zst',
} as const

/** Signs the exact release bytes into the bytes of a Sigstore bundle. A signer's own refusal reaches the person. */
export async function signRelease(payload: Uint8Array, signer: Signer): Promise<Uint8Array> {
  try {
    const envelope = await signEnvelopeWith(releasePayloadType, payload, [signer])
    return dsseBundleOf(envelope, signer.keyid)
  } catch (error) {
    if (error instanceof BuildError) throw error
    throw releaseSignFailed(error instanceof Error ? error.message.replace(/\.$/u, '') : 'unknown')
  }
}

/** What the written files are checked against: the keys that may have signed them. */
export interface WrittenCheck {
  readonly keys: readonly PublicKeyRef[]
}

const readC8 = (bytes: Buffer): Release => {
  const checked = checkRelease(JSON.parse(bytes.toString('utf8')))
  if (!checked.ok) throw releaseCheckFailed('the written release.json does not match C8')
  return checked.value
}

const checkSource = (folder: string, release: Release): void => {
  if (release.source_build === undefined) return
  const bytes = readFileSync(join(folder, releaseFiles.source))
  if (digestOf(bytes) !== release.source_build.digest)
    throw releaseCheckFailed(
      'the written source.tar.zst does not have the digest the release names',
    )
}

/** Reads a written release back and refuses it unless every check passes. */
export async function checkWritten(folder: string, { keys }: WrittenCheck): Promise<void> {
  const payload = readFileSync(join(folder, releaseFiles.release))
  const release = readC8(payload)
  const envelope = envelopeOfBundle(readFileSync(join(folder, releaseFiles.bundle)))
  if (!Buffer.from(envelope.payload, 'base64').equals(payload))
    throw releaseCheckFailed('the signed payload differs from the written release.json')
  if (keys.length === 0)
    throw releaseCheckFailed(
      "the signing key is not in .baori/trust/trust-policy.json; add it with Egret's client",
    )
  const verified = await verifyEnvelope(JSON.stringify(envelope), {
    payloadType: releasePayloadType,
    keys: [...keys],
  })
  if (!verified.ok) throw releaseCheckFailed(verified.refusal.sentence.replace(/\.$/u, ''))
  checkSource(folder, release)
}

/** Checks the release before this one, held on this laptop, the way a written release is checked. */
export async function checkPrevious(
  folder: string,
  sequence: number,
  keys: readonly PublicKeyRef[],
): Promise<void> {
  try {
    await checkWritten(folder, { keys })
  } catch {
    throw releaseInputBroken(
      `.baori/ship/${String(sequence)}`,
      'its signed bundle or files do not check out, so it cannot be the release before this one',
    )
  }
}
