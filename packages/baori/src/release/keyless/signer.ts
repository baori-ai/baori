/**
 * The keyless signer behind one interface: an ephemeral P-256 key, a Fulcio certificate for it, then per payload a
 * DSSE signature, a Rekor entry and a Sigstore bundle v0.3 (leaf certificate with its SCT, the entry with its signed
 * entry timestamp, inclusion proof and checkpoint). Every bundle passes verifyKeyless against the trusted root and a
 * pinned CI identity before it is handed back; a refused bundle is never emitted.
 *
 * The Sigstore bundle stays exactly as the protocol needs. Baori's two release locks (C3, FR-15) go beside it: the
 * session's lock writes release.locks.json from the stored CI release lock generation, and a keyless session started
 * without that generation refuses to lock, so a release signed by Sigstore alone never passes as locked.
 */
import {
  X509Certificate,
  createPublicKey,
  generateKeyPairSync,
  sign,
  type KeyObject,
} from 'node:crypto'

import { pae, verifyKeyless, type KeylessIdentity, type PayloadType } from '@baori/contract/signing'

import { lockRelease, type ReleaseLocks } from '../ci/release-locks.js'
import { releaseSignFailed } from '../release-errors.js'
import type { KeylessSetting } from './endpoints.js'
import { fulcioClaims } from './der.js'
import { fulcioChain } from './fulcio.js'
import { budgetFrom, type Budget, type SigstoreNet } from './net.js'
import { bundleOf, envelopeOf } from './bundle.js'
import { rekorEntry } from './rekor.js'

/** What a keyless signer adds to a Signer: the bundle it makes and the check of a bundle it made. */
export interface KeylessSigning {
  readonly bundle: (payloadType: PayloadType, payload: Uint8Array) => Promise<Uint8Array>
  readonly check: (bundle: Uint8Array, payloadType: PayloadType) => Promise<KeylessIdentity>
}

/** A signer that signs keyless: its key id is the certificate's subject URI. */
interface KeylessSigner {
  readonly keyid: string
  readonly scheme: 'ecdsa-p256-sha256'
  readonly presence: false
  sign(pae: Uint8Array): Promise<Uint8Array>
  readonly keyless: KeylessSigning
}

/** What starting a keyless signing needs; a test gives the key and the net. */
export interface KeylessStart {
  readonly net: SigstoreNet
  readonly setting: KeylessSetting
  readonly token: string
  readonly pins: readonly KeylessIdentity[]
  readonly now: () => Date
  readonly key?: KeyObject
  /** The stored CI release lock generation whose two locks go beside the Sigstore bundle. */
  readonly locks?: ReleaseLocks | undefined
}

/** A started signing: the leaf certificate's Fulcio claims, its subject URI and the signer. */
export interface KeylessSession {
  readonly claims: ReadonlyMap<string, string>
  readonly subject: string
  readonly signer: KeylessSigner
  /** Writes Baori's two release locks beside the Sigstore bundle of the written release; gives the path written. */
  readonly lock: (folder: string) => Promise<string>
}

const subjectOf = (leaf: X509Certificate): string => {
  const uri = /(?:^|, )URI:([^,]+)/u.exec(leaf.subjectAltName ?? '')?.[1]
  if (uri === undefined) throw releaseSignFailed('the Fulcio certificate names no subject URI')
  return uri
}

const sameKey = (leaf: X509Certificate, key: KeyObject): boolean =>
  leaf.publicKey
    .export({ type: 'spki', format: 'der' })
    .equals(createPublicKey(key).export({ type: 'spki', format: 'der' }))

const trustedCas = (setting: KeylessSetting): X509Certificate[] =>
  (
    (setting.root.sigstore.certificateAuthorities ?? []) as {
      certChain?: { certificates?: { rawBytes?: string }[] }
    }[]
  )
    .flatMap((ca) => ca.certChain?.certificates ?? [])
    .flatMap((cert) => (typeof cert.rawBytes === 'string' ? [cert.rawBytes] : []))
    .map((raw) => new X509Certificate(Buffer.from(raw, 'base64')))

/** The certificate Fulcio gave, read only after its issuer checks out against the trusted root's CAs. */
const leafOf = (
  chain: readonly string[],
  key: KeyObject,
  setting: KeylessSetting,
): X509Certificate => {
  const leaf = new X509Certificate(chain[0] ?? '')
  if (!sameKey(leaf, key)) throw releaseSignFailed('the Fulcio certificate is for another key')
  if (!trustedCas(setting).some((ca) => leaf.checkIssued(ca) && leaf.verify(ca.publicKey)))
    throw releaseSignFailed('the Fulcio certificate was not issued by a CA of the trusted root')
  return leaf
}

/** What a keyless bundle is checked against: the root, the pins of the trust policy and the clock. */
export interface KeylessAgainst {
  readonly setting: KeylessSetting
  readonly pins: readonly KeylessIdentity[]
  readonly now: Date
}

/** Checks a bundle against every pin in turn; gives the pin it matched or refuses with the first refusal. */
export async function checkKeyless(
  bundle: Uint8Array,
  payloadType: PayloadType,
  { setting, pins, now }: KeylessAgainst,
): Promise<KeylessIdentity> {
  if (pins.length === 0)
    throw releaseSignFailed('the trust policy names no keyless CI identity for this CI')
  let refusal = ''
  for (const pin of pins) {
    const verified = await verifyKeyless(bundle, {
      payloadType,
      keyless: { identity: pin, trustedRoot: setting.root.bytes },
      now,
    })
    if (verified.ok) return pin
    refusal ||= verified.refusal.code
  }
  throw releaseSignFailed(`the keyless bundle did not verify (${refusal})`)
}

const signDer = (key: KeyObject, bytes: Uint8Array): Uint8Array =>
  new Uint8Array(sign('sha256', bytes, { key, dsaEncoding: 'der' }))

const ephemeral = (): KeyObject =>
  generateKeyPairSync('ec', { namedCurve: 'prime256v1' }).privateKey

/** What one signing holds after Fulcio: the key, its certificate and the budget Rekor shares. */
interface Certified {
  readonly key: KeyObject
  readonly leaf: X509Certificate
  readonly budget: Budget
}

const signingWith = (start: KeylessStart, { key, leaf, budget }: Certified): KeylessSigning => {
  const check = (bytes: Uint8Array, payloadType: PayloadType): Promise<KeylessIdentity> =>
    checkKeyless(bytes, payloadType, { setting: start.setting, pins: start.pins, now: start.now() })
  const bundle = async (payloadType: PayloadType, payload: Uint8Array): Promise<Uint8Array> => {
    const signed = { payloadType, payload, sig: signDer(key, pae(payloadType, payload)) }
    const line = { net: start.net, budget, base: start.setting.rekor }
    const entry = await rekorEntry(line, envelopeOf(signed), leaf.toString())
    const bytes = bundleOf(signed, leaf, entry)
    await check(bytes, payloadType)
    return bytes
  }
  return { bundle, check }
}

/** Starts a keyless signing: the key, then the Fulcio certificate; Rekor is called per bundle. */
export async function startKeyless(start: KeylessStart): Promise<KeylessSession> {
  const key = start.key ?? ephemeral()
  const budget = budgetFrom(start.net)
  const line = { net: start.net, budget, base: start.setting.fulcio }
  const chain = await fulcioChain(line, start.token, key)
  const leaf = leafOf(chain, key, start.setting)
  const subject = subjectOf(leaf)
  const signer: KeylessSigner = {
    keyid: subject,
    scheme: 'ecdsa-p256-sha256',
    presence: false,
    sign: (bytes) => Promise.resolve(signDer(key, bytes)),
    keyless: signingWith(start, { key, leaf, budget }),
  }
  const lock = (folder: string): Promise<string> =>
    start.locks === undefined
      ? Promise.reject(
          releaseSignFailed(
            "no stored CI release lock generation is set, and a release signed by Sigstore alone does not carry Baori's two release locks",
          ),
        )
      : lockRelease(folder, start.locks)
  return { claims: fulcioClaims(leaf.raw), subject, signer, lock }
}
