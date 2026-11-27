/**
 * Signing a release and checking what was written: the exact release.json bytes go into one DSSE envelope through the
 * Signer seam, carried in a Sigstore bundle v0.3 with the key id as its hint. The check reads the written files back:
 * C8, the payload equals release.json byte for byte, the signature verifies, and the source archive has its digest.
 * A keyless signer makes its own bundle (certificate and Rekor entry); the bundle bytes it made are remembered with
 * its check, so the written copy is verified keyless again, and SigstoreUnreachable passes through untouched so
 * baori release --ci can fall back for a test release.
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
import type { KeylessSigning } from './keyless/signer.js'
import { SigstoreUnreachable } from './keyless/net.js'
import { releaseCheckFailed, releaseInputBroken, releaseSignFailed } from './release-errors.js'

/** The payload type of a release envelope. */
const releasePayloadType = 'application/vnd.baori.release.v1+json'

/** The file names of a written release. */
export const releaseFiles = {
  release: 'release.json',
  bundle: 'release.sigstore.json',
  source: 'source.tar.zst',
} as const

/** The keyless checks of the bundles signed in this process, by the digest of the bundle bytes. */
const keylessChecks = new Map<string, KeylessSigning['check']>()

const keylessOf = (signer: Signer): KeylessSigning | undefined =>
  (signer as Signer & { readonly keyless?: KeylessSigning }).keyless

const signedBy = async (payload: Uint8Array, signer: Signer): Promise<Uint8Array> => {
  const keyless = keylessOf(signer)
  if (keyless === undefined) {
    const envelope = await signEnvelopeWith(releasePayloadType, payload, [signer])
    return dsseBundleOf(envelope, signer.keyid)
  }
  const bundle = await keyless.bundle(releasePayloadType, payload)
  keylessChecks.set(digestOf(bundle), keyless.check)
  return bundle
}

/** Signs the exact release bytes into the bytes of a Sigstore bundle. A signer's own refusal reaches the person. */
export async function signRelease(payload: Uint8Array, signer: Signer): Promise<Uint8Array> {
  try {
    return await signedBy(payload, signer)
  } catch (error) {
    if (error instanceof BuildError || error instanceof SigstoreUnreachable) throw error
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

/** Checks a keyless bundle this process signed: the same keyless check again, and the payload is release.json. */
const checkKeylessWritten = async (
  bundle: Buffer,
  payload: Buffer,
  check: KeylessSigning['check'],
): Promise<void> => {
  const signed = (JSON.parse(bundle.toString('utf8')) as { dsseEnvelope?: { payload?: unknown } })
    .dsseEnvelope?.payload
  if (typeof signed !== 'string' || !Buffer.from(signed, 'base64').equals(payload))
    throw releaseCheckFailed('the signed payload differs from the written release.json')
  try {
    await check(bundle, releasePayloadType)
  } catch (error) {
    throw releaseCheckFailed(error instanceof Error ? error.message.replace(/\.$/u, '') : 'unknown')
  }
}

/** Reads a written release back and refuses it unless every check passes. */
export async function checkWritten(folder: string, { keys }: WrittenCheck): Promise<void> {
  const payload = readFileSync(join(folder, releaseFiles.release))
  const release = readC8(payload)
  const bundle = readFileSync(join(folder, releaseFiles.bundle))
  const keyless = keylessChecks.get(digestOf(bundle))
  if (keyless !== undefined) {
    await checkKeylessWritten(bundle, payload, keyless)
    checkSource(folder, release)
    return
  }
  const envelope = envelopeOfBundle(bundle)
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
