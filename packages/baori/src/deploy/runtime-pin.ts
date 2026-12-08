/**
 * The runtime pin check of the server set-up, the TypeScript twin of runtime/cmd/deploy/pin.go: the runtime-pin.json
 * this Baori version ships is checked with the release-key.pub shipped beside it. Both are read from the package
 * itself, never from an option, a variable or a runtime/ folder, so no caller can supply another key.
 *
 * release-key.pub is Baori's release key generation: a JSON list of key records (FR-48), exactly one key of each
 * algorithm the suite's signing.longLived names, all of one generation. Each pinned image carries its cosign
 * signature, checked with the generation's ECDSA P-256 key, and Baori's two release locks (C3, FR-15): one DSSE
 * signature {keyid, sig} per lock over the PAE of the release payload type and the image payload. A cosign- or
 * Sigstore-only pin, or a pin with one lock, is refused.
 */
import { readFileSync } from 'node:fs'

import { CryptoRefusal, verifyRequest, type KeyRecord } from '@baori/contract/crypto'

import { deployPinRefused } from '../errors/deploy/deploy-errors.js'
import { lockedBy, releaseKeyOf } from './release-key.js'

export { lockedBy, releaseLockPayloadType } from './release-key.js'

/** The two shipped files as text: the pin and the release public key. */
export interface ShippedPin {
  readonly pin: string
  readonly key: string
}

/** The type every cosign simple-signing payload names, as the Go check reads it. */
const simpleSigningType = 'cosign container image signature'
const digestForm = /^sha256:[0-9a-f]{64}$/u

/** Reads runtime-pin.json and release-key.pub from the root of the installed baori package. */
export function readShippedPin(): ShippedPin {
  const at = (name: string): string => {
    try {
      return readFileSync(new URL(`../../${name}`, import.meta.url), 'utf8')
    } catch {
      throw deployPinRefused(`${name} is not in the installed baori package`)
    }
  }
  return { pin: at('runtime-pin.json'), key: at('release-key.pub') }
}

interface PinnedImage {
  readonly image?: unknown
  readonly payload?: unknown
  readonly signature?: unknown
  readonly locks?: unknown
}

/** A docker reference without its tag or digest. */
function repositoryOf(reference: string): string {
  const name = reference.split('@')[0] ?? ''
  const colon = name.lastIndexOf(':')
  return colon > name.lastIndexOf('/') ? name.slice(0, colon) : name
}

/** The base64 signature a cosign bundle holds, in the newer or the older form. */
function bundled(text: string): Buffer {
  let parsed: { base64Signature?: unknown; messageSignature?: { signature?: unknown } } | null
  try {
    parsed = JSON.parse(text) as typeof parsed
  } catch {
    parsed = null
  }
  const inner = parsed?.messageSignature?.signature ?? parsed?.base64Signature
  if (typeof inner !== 'string' || inner === '')
    throw deployPinRefused('the pin signature bundle holds no signature')
  return Buffer.from(inner, 'base64')
}

/** The DER signature: from a cosign bundle, from base64 text, or the bytes as they are. */
function derOf(signature: Buffer): Buffer {
  const text = signature.toString('utf8').trim()
  if (text.startsWith('{')) return bundled(text)
  return /^[A-Za-z0-9+/]+={0,2}$/u.test(text) ? Buffer.from(text, 'base64') : signature
}

function signedPayloadOf(payload: Buffer, digest: string, repository: string): void {
  let document: {
    critical?: {
      type?: unknown
      image?: { 'docker-manifest-digest'?: unknown }
      identity?: { 'docker-reference'?: unknown }
    }
  }
  try {
    document = JSON.parse(payload.toString('utf8')) as typeof document
  } catch {
    throw deployPinRefused('the pin payload is not a signed image document')
  }
  const critical = document.critical
  if (critical?.type !== simpleSigningType)
    throw deployPinRefused('the pin payload is not a signed image document')
  if (critical.image?.['docker-manifest-digest'] !== digest)
    throw deployPinRefused("the runtime image's digest differs from the pin")
  const named = critical.identity?.['docker-reference']
  if (typeof named === 'string' && named !== '' && repositoryOf(named) !== repository)
    throw deployPinRefused("the runtime image's repository differs from the pin")
}

/** The pinned runtime and the key text, or undefined for an unfilled pin; a half filled pin is refused. */
function filledOf(
  shipped: ShippedPin,
): { runtime: PinnedImage; image: string; key: string } | undefined {
  let pin: { runtime?: PinnedImage } | null
  try {
    pin = JSON.parse(shipped.pin) as { runtime?: PinnedImage } | null
  } catch {
    throw deployPinRefused('runtime-pin.json is not readable')
  }
  const runtime = pin?.runtime ?? {}
  const image = typeof runtime.image === 'string' ? runtime.image : ''
  const key = shipped.key.trim()
  if (image === '' && key === '') return undefined
  if (image === '') throw deployPinRefused('this Baori version pins no runtime image')
  if (key === '') throw deployPinRefused('this Baori version carries no release key')
  return { runtime, image, key }
}

/** The cosign signature over the payload, checked with the release generation's ECDSA P-256 key. */
function signedBy(key: KeyRecord, payload: Buffer, signature: string): void {
  const sig = { keyid: key.kid, sig: derOf(Buffer.from(signature, 'base64')).toString('base64') }
  try {
    verifyRequest(key, payload, sig)
  } catch (error) {
    if (!(error instanceof CryptoRefusal)) throw error
    throw deployPinRefused("the pinned image's signature does not verify with Baori's release key")
  }
}

/**
 * The runtime image the shipped pin names, once its signature verifies with the shipped release key. An unfilled pin
 * (no image and no key, as the repository holds them until the release pipeline fills both) gives undefined: the
 * deploy program the runner runs carries the same unfilled pin and refuses it itself. A half filled pin, an image not
 * named by digest, a payload naming another digest, a signature another key made and a pin without both of Baori's
 * release locks (cosign or Sigstore alone, or one lock) are each refused.
 */
export function checkedRuntime(shipped: ShippedPin, now: Date = new Date()): string | undefined {
  const filled = filledOf(shipped)
  if (filled === undefined) return undefined
  const key = releaseKeyOf(filled.key)
  const [name = '', digest = ''] = filled.image.split('@')
  if (!digestForm.test(digest)) throw deployPinRefused('the pinned image is not named by digest')
  const { payload, signature } = filled.runtime
  if (typeof payload !== 'string' || typeof signature !== 'string')
    throw deployPinRefused('the pinned image is not signed')
  const bytes = Buffer.from(payload, 'base64')
  signedPayloadOf(bytes, digest, repositoryOf(name))
  signedBy(key.ecdsa, bytes, signature)
  lockedBy({ records: key.records, payload: bytes, locks: filled.runtime.locks, now })
  return filled.image
}
