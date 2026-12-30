/**
 * The presence helper adapter (ruling Q1): a Signer that asks the external helper to sign PAE bytes after the person
 * confirms on their device, over the signer-helper protocol. Every signature it returns is checked against the
 * expected public key and the exact PAE bytes before use; anything else is refused. The helper keeps the one device
 * lock its hardware allows (chief ruling C4): it never signs ML-DSA-65, and a record Baori stores after checking it
 * carries Baori's own two locks and names this key id.
 */
import { constants, createPublicKey, verify } from 'node:crypto'
import type { KeyObject } from 'node:crypto'

import { checkConfigVersion, checkSignerReply, checkSignerRequest } from '@baori/contract'
import type { SignerHelperKeyStore, SignerHelperReply } from '@baori/contract'

import {
  signerCancelled,
  signerHelperDeviceFailed,
  signerHelperKeyMismatch,
  signerHelperNoKey,
  signerHelperReply,
  signerHelperTestBuild,
  signerHelperTimeout,
  type SignerRefusal,
} from './errors.ts'
import type { ProjectRef, Signer, SignerScheme } from './types.ts'
import { resolveHelper } from './helper/path.ts'
import { runHelper } from './helper/run.ts'
import { keyIdOf } from './local-key.ts'
import type { Laptop } from './places.ts'

/** The strict key the helper signs with, as the trust policy names it: its key id and SPKI DER public key, base64. */
export interface PresenceKey {
  readonly keyid: string
  readonly publicKey: string
}

/** Where the helper runs: the project, the laptop, and the fixed install location (tests point it elsewhere). */
export interface HelperPlace {
  readonly project: ProjectRef
  readonly laptop: Laptop
  readonly installed?: string | undefined
}

interface Expected {
  readonly keyid: string
  readonly scheme: SignerScheme
  readonly key: KeyObject
}

const schemeOf = (key: KeyObject): SignerScheme | undefined => {
  const details = key.asymmetricKeyDetails ?? {}
  if (key.asymmetricKeyType === 'ec' && details.namedCurve === 'prime256v1')
    return 'ecdsa-p256-sha256'
  if (key.asymmetricKeyType === 'rsa' && (details.modulusLength ?? 0) >= 2048)
    return 'rsa-pkcs1v15-sha256'
  return undefined
}

/** The key as the policy names it, or signer-helper-key-mismatch when it is not one a presence helper may hold. */
export function expectedOf(presence: PresenceKey): Expected {
  const spki = Buffer.from(presence.publicKey, 'base64')
  if (keyIdOf(spki) !== presence.keyid) throw signerHelperKeyMismatch()
  let key: KeyObject
  try {
    key = createPublicKey({ key: spki, format: 'der', type: 'spki' })
  } catch {
    throw signerHelperKeyMismatch()
  }
  const scheme = schemeOf(key)
  if (scheme === undefined) throw signerHelperKeyMismatch()
  return { keyid: presence.keyid, scheme, key }
}

const configVersionType = 'application/vnd.baori.config-version.v1+json'

/** The payload type and payload bytes a PAE carries, or an empty type when the bytes are not a DSSE v1 PAE. */
const paeParts = (pae: Uint8Array): { type: string; body: Buffer } => {
  const bytes = Buffer.from(pae)
  const text = bytes.toString('latin1')
  const head = /^DSSEv1 ([1-9][0-9]{0,3}) /.exec(text)
  if (head === null) return { type: '', body: Buffer.alloc(0) }
  const type = text.slice(head[0].length, head[0].length + Number(head[1]))
  const rest = text.slice(head[0].length + type.length)
  const size = /^ (0|[1-9][0-9]{0,9}) /.exec(rest)
  if (size === null) return { type, body: Buffer.alloc(0) }
  const start = head[0].length + type.length + size[0].length
  const body = bytes.subarray(start)
  return { type, body: body.length === Number(size[1]) ? body : Buffer.alloc(0) }
}

const parsed = (body: Buffer): unknown => {
  try {
    return JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(body))
  } catch {
    return undefined
  }
}

/** A config version is signed only when its exact payload bytes pass checkConfigVersion. */
const signable = ({ type, body }: { type: string; body: Buffer }): boolean =>
  type !== configVersionType || checkConfigVersion(parsed(body)).ok

function requestLine(keyid: string, pae: Uint8Array): string {
  const parts = paeParts(pae)
  const request = {
    protocol: 1,
    op: 'sign',
    key_id: keyid,
    payload_type: parts.type,
    pae_base64: Buffer.from(pae).toString('base64'),
  }
  if (!checkSignerRequest(request).ok || !signable(parts))
    throw new Error(
      'Only a Baori release, trust policy, config version that passes its check, approval statement or erase request of at most 1.4 MB can be signed through the presence helper. Sign one of those, then sign again.',
    )
  return JSON.stringify(request)
}

const strictUtf8 = new TextDecoder('utf-8', { fatal: true })

/** Reads the one reply line of the helper, or signer-helper-reply. */
export function replyOf(output: Buffer): SignerHelperReply {
  const body = output.at(-1) === 0x0a ? output.subarray(0, -1) : output
  try {
    const text = strictUtf8.decode(body)
    if (text.includes('\n')) throw signerHelperReply()
    const checked = checkSignerReply(JSON.parse(text))
    if (checked.ok) return checked.value
  } catch {
    throw signerHelperReply()
  }
  throw signerHelperReply()
}

const refusals: ReadonlyMap<string, () => SignerRefusal> = new Map([
  ['cancelled', signerCancelled],
  ['no-key', signerHelperNoKey],
  ['device-failed', signerHelperDeviceFailed],
  ['timed-out', signerHelperTimeout],
])

/** What a reply that says no means to the person; a code Baori does not know is a reply it cannot read. */
export const refusedAs = (code: string): SignerRefusal =>
  (refusals.get(code) ?? signerHelperReply)()

/** Refuses the answer of a test build, whose key sits in software and counts for nobody's presence. */
export function realStore(store: SignerHelperKeyStore | undefined): void {
  if (store === 'software') throw signerHelperTestBuild()
}

const verified = (expected: Expected, pae: Uint8Array, sig: Buffer): boolean => {
  if (expected.scheme === 'ecdsa-p256-sha256')
    return verify('sha256', pae, { key: expected.key, dsaEncoding: 'der' }, sig)
  return verify('sha256', pae, { key: expected.key, padding: constants.RSA_PKCS1_PADDING }, sig)
}

function signatureOf(reply: SignerHelperReply, expected: Expected, pae: Uint8Array): Uint8Array {
  if (!reply.ok) throw refusedAs(reply.code)
  if (!('signature_base64' in reply)) throw signerHelperReply()
  realStore(reply.store)
  if (reply.key_id !== expected.keyid || reply.scheme !== expected.scheme)
    throw signerHelperKeyMismatch()
  const sig = Buffer.from(reply.signature_base64, 'base64')
  if (!verified(expected, pae, sig)) throw signerHelperKeyMismatch()
  return new Uint8Array(sig)
}

/**
 * The presence helper's Signer for one strict key. Resolves the helper first, so a missing helper is refused before
 * anything is built; each sign runs the helper once and returns only a signature that verifies.
 */
export async function presenceSigner(presence: PresenceKey, place: HelperPlace): Promise<Signer> {
  const expected = expectedOf(presence)
  const path = await resolveHelper(place.project, place.laptop, place.installed)
  return {
    keyid: expected.keyid,
    scheme: expected.scheme,
    presence: true,
    sign: async (pae) => {
      const output = await runHelper(path, requestLine(expected.keyid, pae), place.laptop)
      return signatureOf(replyOf(output), expected, pae)
    },
  }
}
