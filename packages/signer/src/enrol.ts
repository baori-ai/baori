/**
 * Enrolment and the key store: what the installed presence helper says of the key it holds. The helper gives the public
 * key and where the private one sits, and nothing here makes, changes or replaces a key.
 */
import type { SignerHelperKeyStore, SignerHelperPublicKey } from '@baori/contract'

import { signerHelperKeyMismatch, signerHelperReply } from './errors.ts'
import { resolveHelper, resolveInstalled } from './helper-path.ts'
import { runHelper } from './helper-run.ts'
import {
  expectedOf,
  realStore,
  refusedAs,
  replyOf,
  type HelperPlace,
  type PresenceKey,
} from './presence.ts'

/** Where a key that counts as presence sits, as its helper says; the protocol carries no attestation. */
export type PresenceStore = Exclude<SignerHelperKeyStore, 'software'>

/** The P-256 key a helper holds, checked: its id is the digest of its public key. */
export interface HeldKey extends PresenceKey {
  readonly store: PresenceStore
}

async function publicKeyFrom(
  path: string,
  place: HelperPlace,
  keyid?: string,
): Promise<SignerHelperPublicKey> {
  const request = {
    protocol: 1,
    op: 'public-key',
    ...(keyid === undefined ? {} : { key_id: keyid }),
  }
  const reply = replyOf(await runHelper(path, JSON.stringify(request), place.laptop))
  if (!reply.ok) throw refusedAs(reply.code)
  if (!('public_key_base64' in reply)) throw signerHelperReply()
  return reply
}

function heldOf(reply: SignerHelperPublicKey): HeldKey {
  const key = { keyid: reply.key_id, publicKey: reply.public_key_base64 }
  if (expectedOf(key).scheme !== reply.scheme) throw signerHelperKeyMismatch()
  realStore(reply.store)
  if (reply.store === undefined || reply.store === 'software') throw signerHelperReply()
  if (reply.scheme !== 'ecdsa-p256-sha256') throw signerHelperReply()
  return { ...key, store: reply.store }
}

/** The one key the installed helper holds, to enrol it. Only the helper at the fixed location is asked. */
export async function installedKey(place: HelperPlace): Promise<HeldKey> {
  const path = await resolveInstalled(place.project, place.laptop, place.installed)
  return heldOf(await publicKeyFrom(path, place))
}

/** Where the helper says the private key of an enrolled key sits, for the trust policy to record. */
export async function presenceStore(key: PresenceKey, place: HelperPlace): Promise<PresenceStore> {
  const path = await resolveHelper(place.project, place.laptop, place.installed)
  const held = heldOf(await publicKeyFrom(path, place, key.keyid))
  if (held.keyid !== key.keyid) throw signerHelperKeyMismatch()
  return held.store
}
